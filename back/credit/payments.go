package credit

import (
	"database/sql"
	"errors"
	"strings"
	"time"
)

var ErrInvoiceNotFound = errors.New("invoice not found")
var ErrPaymentConflict = errors.New("invalid or duplicate payment")
var ErrFuturePayment = errors.New("payment date cannot be in the future")

type PaymentInput struct {
	Amount         int64  `json:"amount"`
	PaymentDate    string `json:"payment_date"`
	IdempotencyKey string `json:"idempotency_key"`
}

func (s *Service) PayInvoice(user, invoiceID int64, input PaymentInput) (int64, error) {
	return s.payInvoiceAt(user, invoiceID, input, time.Now())
}

func (s *Service) payInvoiceAt(user, invoiceID int64, input PaymentInput, now time.Time) (int64, error) {
	if input.Amount < 1 || strings.TrimSpace(input.IdempotencyKey) == "" || len(input.IdempotencyKey) > 200 {
		return 0, ErrPaymentConflict
	}
	d, err := time.Parse("2006-01-02", input.PaymentDate)
	if err != nil || d.Format("2006-01-02") != input.PaymentDate {
		return 0, ErrPaymentConflict
	}
	if input.PaymentDate > CivilDate(now).Format("2006-01-02") {
		return 0, ErrFuturePayment
	}
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var priorID, priorInvoice, priorAmount int64
	var priorDate string
	err = tx.QueryRow(`SELECT id,invoice_id,amount,payment_date FROM credit_invoice_payments WHERE user_id=? AND idempotency_key=?`, user, input.IdempotencyKey).Scan(&priorID, &priorInvoice, &priorAmount, &priorDate)
	if err == nil {
		if priorInvoice != invoiceID || priorAmount != input.Amount || priorDate != input.PaymentDate {
			return 0, ErrPaymentConflict
		}
		return priorID, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	var card int64
	err = tx.QueryRow(`SELECT card_id FROM credit_invoices WHERE id=? AND user_id=?`, invoiceID, user).Scan(&card)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrInvoiceNotFound
	}
	if err != nil {
		return 0, err
	}
	result, err := tx.Exec(`UPDATE credit_cards SET id=id WHERE id=? AND user_id=?`, card, user)
	if err != nil {
		return 0, err
	}
	if n, e := result.RowsAffected(); e != nil {
		return 0, e
	} else if n != 1 {
		return 0, ErrCardNotFound
	}
	var existingID, existingInvoice, existingAmount int64
	var existingDate string
	err = tx.QueryRow(`SELECT id,invoice_id,amount,payment_date FROM credit_invoice_payments WHERE user_id=? AND idempotency_key=?`, user, input.IdempotencyKey).Scan(&existingID, &existingInvoice, &existingAmount, &existingDate)
	if err == nil {
		if existingInvoice != invoiceID || existingAmount != input.Amount || existingDate != input.PaymentDate {
			return 0, ErrPaymentConflict
		}
		return existingID, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	var total, paid int64
	var status string
	err = tx.QueryRow(`SELECT status,COALESCE((SELECT SUM(amount) FROM credit_installments WHERE invoice_id=? AND status!='CANCELED'),0),COALESCE((SELECT SUM(amount) FROM credit_effective_payments WHERE invoice_id=?),0)-COALESCE((SELECT SUM(amount) FROM credit_refund_allocations WHERE invoice_id=?),0) FROM credit_invoices WHERE id=? AND user_id=?`, invoiceID, invoiceID, invoiceID, invoiceID, user).Scan(&status, &total, &paid)
	if err != nil {
		return 0, err
	}
	balance := total - paid
	if status == "PAID" || balance <= 0 || input.Amount > balance {
		return 0, ErrPaymentConflict
	}
	category, err := ledgerCategory(tx, user, nil)
	if err != nil {
		return 0, err
	}
	result, err = tx.Exec(`INSERT INTO transactions(type,name,category_id,user_id,amount,date,status,financial_role) VALUES('EXPENSE','Pagamento de fatura',?,?,?,?,'PAID','INVOICE_PAYMENT')`, category, user, input.Amount, input.PaymentDate)
	if err != nil {
		return 0, err
	}
	transactionID, err := result.LastInsertId()
	if err != nil {
		return 0, err
	}
	result, err = tx.Exec(`INSERT INTO credit_invoice_payments(user_id,card_id,invoice_id,transaction_id,amount,payment_date,idempotency_key) VALUES(?,?,?,?,?,?,?)`, user, card, invoiceID, transactionID, input.Amount, input.PaymentDate, input.IdempotencyKey)
	if err != nil {
		return 0, err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return 0, err
	}
	if _, err = tx.Exec(`INSERT OR IGNORE INTO credit_payment_purchase_locks(payment_id,purchase_id) SELECT ?,purchase_id FROM credit_installments WHERE invoice_id=? AND user_id=? AND status!='CANCELED'`, id, invoiceID, user); err != nil {
		return 0, err
	}
	if err = syncInvoiceTx(tx, user, invoiceID, now); err != nil {
		return 0, err
	}
	if err = tx.Commit(); err != nil {
		return 0, err
	}
	return id, nil
}
