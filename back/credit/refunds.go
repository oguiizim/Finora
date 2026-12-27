package credit

import (
	"database/sql"
	"errors"
	"strings"
	"time"
)

type RefundInput struct {
	RefundDate     string `json:"refund_date"`
	IdempotencyKey string `json:"idempotency_key"`
}

// RefundPurchase records a cash refund already received by the user. Payments
// are allocated to uncancelled installments in insertion order per invoice.
func (s *Service) RefundPurchase(user, purchase int64, input RefundInput) (int64, error) {
	d, err := time.Parse("2006-01-02", input.RefundDate)
	if err != nil || d.Format("2006-01-02") != input.RefundDate || strings.TrimSpace(input.IdempotencyKey) == "" || len(input.IdempotencyKey) > 200 {
		return 0, ErrPaymentConflict
	}
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var card, expenseTransaction int64
	var status string
	err = tx.QueryRow(`SELECT card_id,transaction_id,status FROM credit_purchases WHERE id=? AND user_id=?`, purchase, user).Scan(&card, &expenseTransaction, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrPurchaseNotFound
	}
	if err != nil {
		return 0, err
	}
	r, err := tx.Exec(`UPDATE credit_cards SET id=id WHERE id=? AND user_id=?`, card, user)
	if err != nil {
		return 0, err
	}
	n, err := r.RowsAffected()
	if err != nil {
		return 0, err
	}
	if n != 1 {
		return 0, ErrCardNotFound
	}
	var existingID, existingPurchase int64
	var existingDate string
	err = tx.QueryRow(`SELECT id,purchase_id,refund_date FROM credit_refunds WHERE user_id=? AND idempotency_key=?`, user, input.IdempotencyKey).Scan(&existingID, &existingPurchase, &existingDate)
	if err == nil {
		if existingPurchase != purchase || existingDate != input.RefundDate {
			return 0, ErrPaymentConflict
		}
		return existingID, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	if status != "ACTIVE" {
		return 0, ErrPurchaseConflict
	}
	rows, err := tx.Query(`SELECT id,invoice_id,amount FROM credit_installments WHERE purchase_id=? AND user_id=? AND status!='CANCELED' ORDER BY id`, purchase, user)
	if err != nil {
		return 0, err
	}
	type part struct{ id, invoice, amount int64 }
	parts := []part{}
	for rows.Next() {
		var p part
		if err = rows.Scan(&p.id, &p.invoice, &p.amount); err != nil {
			rows.Close()
			return 0, err
		}
		parts = append(parts, p)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return 0, err
	}
	alloc := map[int64]int64{}
	total := int64(0)
	for _, p := range parts {
		var paid, refunded, earlier int64
		if err = tx.QueryRow(`SELECT COALESCE(SUM(amount),0) FROM credit_effective_payments WHERE invoice_id=?`, p.invoice).Scan(&paid); err != nil {
			return 0, err
		}
		if err = tx.QueryRow(`SELECT COALESCE(SUM(amount),0) FROM credit_refund_allocations WHERE invoice_id=?`, p.invoice).Scan(&refunded); err != nil {
			return 0, err
		}
		if err = tx.QueryRow(`SELECT COALESCE(SUM(amount),0) FROM credit_installments WHERE invoice_id=? AND id<? AND status!='CANCELED'`, p.invoice, p.id).Scan(&earlier); err != nil {
			return 0, err
		}
		amount := paid - refunded - earlier
		if amount < 0 {
			amount = 0
		}
		if amount > p.amount {
			amount = p.amount
		}
		if amount > 0 {
			alloc[p.invoice] += amount
			total += amount
		}
	}
	if total == 0 {
		return 0, ErrPurchaseConflict
	}
	category, err := ledgerCategory(tx, user, nil)
	if err != nil {
		return 0, err
	}
	r, err = tx.Exec(`INSERT INTO transactions(type,name,category_id,user_id,amount,date,status,financial_role) VALUES('INCOME','Estorno de compra',?,?,?,?,'PAID','CREDIT_PURCHASE')`, category, user, total, input.RefundDate)
	if err != nil {
		return 0, err
	}
	transactionID, err := r.LastInsertId()
	if err != nil {
		return 0, err
	}
	r, err = tx.Exec(`INSERT INTO credit_refunds(user_id,card_id,purchase_id,transaction_id,refunded_amount,refund_date,idempotency_key) VALUES(?,?,?,?,?,?,?)`, user, card, purchase, transactionID, total, input.RefundDate, input.IdempotencyKey)
	if err != nil {
		return 0, err
	}
	refundID, err := r.LastInsertId()
	if err != nil {
		return 0, err
	}
	for invoice, amount := range alloc {
		if _, err = tx.Exec(`INSERT INTO credit_refund_allocations(refund_id,invoice_id,amount) VALUES(?,?,?)`, refundID, invoice, amount); err != nil {
			return 0, err
		}
	}
	if _, err = tx.Exec(`UPDATE credit_installments SET status='CANCELED' WHERE purchase_id=? AND user_id=?`, purchase, user); err != nil {
		return 0, err
	}
	if _, err = tx.Exec(`UPDATE credit_purchases SET status='CANCELED',updated_at=datetime('now') WHERE id=? AND user_id=?`, purchase, user); err != nil {
		return 0, err
	}
	if _, err = tx.Exec(`UPDATE transactions SET status='CANCELLED',updated_at=datetime('now') WHERE id=? AND user_id=?`, expenseTransaction, user); err != nil {
		return 0, err
	}
	for _, p := range parts {
		if err = syncInvoiceTx(tx, user, p.invoice, time.Now()); err != nil {
			return 0, err
		}
	}
	if err = tx.Commit(); err != nil {
		return 0, err
	}
	return refundID, nil
}
