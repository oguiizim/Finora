package credit

import (
	"database/sql"
	"errors"
	"strings"
	"time"
)

var ErrPaymentNotFound = errors.New("payment not found")
var ErrPaymentHasRefund = errors.New("payment cannot be changed after a refund")

// RevisePayment records a compensating cash movement instead of rewriting the
// original payment. A zero amount means deletion from the active history.
func (s *Service) RevisePayment(user, paymentID, amount int64, key string, now time.Time) error {
	if amount < 0 || strings.TrimSpace(key) == "" || len(key) > 200 {
		return ErrPaymentConflict
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var priorID, priorAmount int64
	err = tx.QueryRow(`SELECT payment_id,result_amount FROM credit_payment_adjustments WHERE user_id=? AND idempotency_key=?`, user, key).Scan(&priorID, &priorAmount)
	if err == nil {
		if priorID == paymentID && priorAmount == amount {
			return nil
		}
		return ErrPaymentConflict
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	err = tx.QueryRow(`SELECT payment_id,result_amount FROM credit_payment_noop_keys WHERE user_id=? AND idempotency_key=?`, user, key).Scan(&priorID, &priorAmount)
	if err == nil {
		if priorID == paymentID && priorAmount == amount {
			return nil
		}
		return ErrPaymentConflict
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	var card, invoice, current int64
	var date string
	err = tx.QueryRow(`SELECT card_id,invoice_id,amount,payment_date FROM credit_effective_payments WHERE id=? AND user_id=?`, paymentID, user).Scan(&card, &invoice, &current, &date)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrPaymentNotFound
	}
	if err != nil {
		return err
	}
	result, err := tx.Exec(`UPDATE credit_cards SET id=id WHERE id=? AND user_id=?`, card, user)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return ErrCardNotFound
	}
	// Re-read under the lock so concurrent revisions cannot overpay the invoice.
	if err = tx.QueryRow(`SELECT amount FROM credit_effective_payments WHERE id=? AND user_id=?`, paymentID, user).Scan(&current); err != nil {
		return err
	}
	if current <= 0 {
		return ErrPaymentConflict
	}
	if current == amount {
		if _, err = tx.Exec(`INSERT INTO credit_payment_noop_keys(user_id,payment_id,result_amount,idempotency_key) VALUES(?,?,?,?)`, user, paymentID, amount, key); err != nil {
			return err
		}
		return tx.Commit()
	}
	var refunded int64
	if err = tx.QueryRow(`SELECT COALESCE(SUM(amount),0) FROM credit_refund_allocations WHERE invoice_id=?`, invoice).Scan(&refunded); err != nil {
		return err
	}
	var total, paid int64
	if err = tx.QueryRow(`SELECT COALESCE((SELECT SUM(amount) FROM credit_installments WHERE invoice_id=? AND status!='CANCELED'),0),COALESCE((SELECT SUM(amount) FROM credit_effective_payments WHERE invoice_id=?),0)`, invoice, invoice).Scan(&total, &paid); err != nil {
		return err
	}
	delta := amount - current
	if paid+delta < refunded {
		return ErrPaymentHasRefund
	}
	if paid+delta-refunded > total {
		return ErrPaymentConflict
	}
	category, err := ledgerCategory(tx, user, nil)
	if err != nil {
		return err
	}
	typeName := "EXPENSE"
	ledgerAmount := delta
	kind := "UPDATE"
	if delta < 0 {
		typeName = "INCOME"
		ledgerAmount = -delta
	}
	if amount == 0 {
		kind = "DELETE"
	}
	result, err = tx.Exec(`INSERT INTO transactions(type,name,category_id,user_id,amount,date,status,financial_role) VALUES(?,'Correção de pagamento de fatura',?,?,?,?,'PAID','INVOICE_PAYMENT')`, typeName, category, user, ledgerAmount, date)
	if err != nil {
		return err
	}
	transactionID, err := result.LastInsertId()
	if err != nil {
		return err
	}
	if _, err = tx.Exec(`INSERT INTO credit_payment_adjustments(user_id,payment_id,transaction_id,delta,result_amount,kind,idempotency_key) VALUES(?,?,?,?,?,?,?)`, user, paymentID, transactionID, delta, amount, kind, key); err != nil {
		return err
	}
	if err = syncInvoiceTx(tx, user, invoice, now); err != nil {
		return err
	}
	return tx.Commit()
}
