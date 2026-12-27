package credit

import (
	"database/sql"
	"errors"
	"time"
)

type Invoice struct {
	ID          int64  `json:"id"`
	CardID      int64  `json:"card_id"`
	ClosingDate string `json:"closing_date"`
	DueDate     string `json:"due_date"`
	Status      string `json:"status"`
	Total       int64  `json:"total"`
	Paid        int64  `json:"paid"`
	Balance     int64  `json:"balance"`
	CreatedAt   string `json:"created_at"`
	UpdatedAt   string `json:"updated_at"`
}

const invoiceSelect = `SELECT i.id,i.card_id,i.closing_date,i.due_date,CASE WHEN i.status='OPEN' AND i.closing_date<? THEN 'CLOSED' ELSE i.status END,COALESCE((SELECT SUM(amount) FROM credit_installments x WHERE x.invoice_id=i.id AND x.status!='CANCELED'),0),COALESCE((SELECT SUM(amount) FROM credit_effective_payments p WHERE p.invoice_id=i.id),0)-COALESCE((SELECT SUM(amount) FROM credit_refund_allocations r WHERE r.invoice_id=i.id),0),i.created_at,i.updated_at FROM credit_invoices i`

func readInvoice(row interface{ Scan(...any) error }) (*Invoice, error) {
	var v Invoice
	err := row.Scan(&v.ID, &v.CardID, &v.ClosingDate, &v.DueDate, &v.Status, &v.Total, &v.Paid, &v.CreatedAt, &v.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrInvoiceNotFound
	}
	if err != nil {
		return nil, err
	}
	v.Balance = v.Total - v.Paid
	return &v, nil
}

func (s *Service) Invoice(user, id int64, now time.Time) (*Invoice, error) {
	if err := s.closeInvoices(user, now); err != nil {
		return nil, err
	}
	return readInvoice(s.db.QueryRow(invoiceSelect+` WHERE i.user_id=? AND i.id=?`, CivilDate(now).Format("2006-01-02"), user, id))
}

// ReopenInvoice repairs invoices closed early by older versions. A billing
// cycle whose closing day has passed cannot be reopened.
func (s *Service) ReopenInvoice(user, id int64, now time.Time) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	// Acquire a write lock before reading the invoice. Otherwise SQLite may
	// reject a read-to-write upgrade when another request updates the card.
	locked, err := tx.Exec(`UPDATE credit_invoices SET updated_at=updated_at WHERE id=? AND user_id=?`, id, user)
	if err != nil {
		return err
	}
	count, err := locked.RowsAffected()
	if err != nil {
		return err
	}
	if count == 0 {
		return ErrInvoiceNotFound
	}
	var card int64
	var closing string
	err = tx.QueryRow(`SELECT card_id,closing_date FROM credit_invoices WHERE id=? AND user_id=?`, id, user).Scan(&card, &closing)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrInvoiceNotFound
	}
	if err != nil {
		return err
	}
	if err = LockCard(tx, user, card); err != nil {
		return err
	}
	if closing < CivilDate(now).Format("2006-01-02") {
		return ErrClosedInvoice
	}
	if _, err = tx.Exec(`UPDATE credit_invoices SET status='OPEN',updated_at=datetime('now') WHERE id=? AND user_id=?`, id, user); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Service) Invoices(user, card int64, now time.Time) ([]Invoice, error) {
	if _, err := s.GetCard(user, card); err != nil {
		return nil, err
	}
	if err := s.closeInvoices(user, now); err != nil {
		return nil, err
	}
	rows, err := s.db.Query(invoiceSelect+` WHERE i.user_id=? AND i.card_id=? ORDER BY i.closing_date`, CivilDate(now).Format("2006-01-02"), user, card)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Invoice{}
	for rows.Next() {
		v, err := readInvoice(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, *v)
	}
	return items, rows.Err()
}

func (s *Service) closeInvoices(user int64, now time.Time) error {
	_, err := s.db.Exec(`UPDATE credit_invoices SET status=CASE WHEN COALESCE((SELECT SUM(amount) FROM credit_installments WHERE invoice_id=credit_invoices.id AND status!='CANCELED'),0)>0 AND COALESCE((SELECT SUM(amount) FROM credit_effective_payments WHERE invoice_id=credit_invoices.id),0)-COALESCE((SELECT SUM(amount) FROM credit_refund_allocations WHERE invoice_id=credit_invoices.id),0)>=COALESCE((SELECT SUM(amount) FROM credit_installments WHERE invoice_id=credit_invoices.id AND status!='CANCELED'),0) THEN 'PAID' ELSE 'CLOSED' END,updated_at=datetime('now') WHERE user_id=? AND status='OPEN' AND closing_date<?`, user, CivilDate(now).Format("2006-01-02"))
	return err
}

// syncInvoiceTx recalculates the invoice and FIFO installment statuses after
// correcting a payment. The card must be locked by the caller.
func syncInvoiceTx(tx *sql.Tx, user, invoice int64, now time.Time) error {
	var closing string
	var total, paid int64
	err := tx.QueryRow(`SELECT closing_date,COALESCE((SELECT SUM(amount) FROM credit_installments WHERE invoice_id=? AND status!='CANCELED'),0),COALESCE((SELECT SUM(amount) FROM credit_effective_payments WHERE invoice_id=?),0)-COALESCE((SELECT SUM(amount) FROM credit_refund_allocations WHERE invoice_id=?),0) FROM credit_invoices WHERE id=? AND user_id=?`, invoice, invoice, invoice, invoice, user).Scan(&closing, &total, &paid)
	if err != nil {
		return err
	}
	if paid < 0 || paid > total {
		return ErrPaymentConflict
	}
	if _, err = tx.Exec(`UPDATE credit_installments SET status='PENDING' WHERE invoice_id=? AND user_id=? AND status='PAID'`, invoice, user); err != nil {
		return err
	}
	rows, err := tx.Query(`SELECT id,amount FROM credit_installments WHERE invoice_id=? AND user_id=? AND status='PENDING' ORDER BY id`, invoice, user)
	if err != nil {
		return err
	}
	type part struct{ id, amount int64 }
	parts := []part{}
	for rows.Next() {
		var p part
		if err = rows.Scan(&p.id, &p.amount); err != nil {
			rows.Close()
			return err
		}
		parts = append(parts, p)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	remaining := paid
	for _, p := range parts {
		if remaining < p.amount {
			break
		}
		remaining -= p.amount
		if _, err = tx.Exec(`UPDATE credit_installments SET status='PAID' WHERE id=?`, p.id); err != nil {
			return err
		}
	}
	status := "OPEN"
	if closing < CivilDate(now).Format("2006-01-02") {
		status = "CLOSED"
		if total > 0 && paid == total {
			status = "PAID"
		}
	}
	_, err = tx.Exec(`UPDATE credit_invoices SET status=?,updated_at=datetime('now') WHERE id=? AND user_id=?`, status, invoice, user)
	return err
}

type Installment struct {
	ID         int64  `json:"id"`
	PurchaseID int64  `json:"purchase_id"`
	InvoiceID  int64  `json:"invoice_id"`
	Number     int    `json:"installment_number"`
	Amount     int64  `json:"amount"`
	Status     string `json:"status"`
	CreatedAt  string `json:"created_at"`
}

func (s *Service) Installments(user, invoice int64) ([]Installment, error) {
	var exists int
	if err := s.db.QueryRow(`SELECT 1 FROM credit_invoices WHERE user_id=? AND id=?`, user, invoice).Scan(&exists); errors.Is(err, sql.ErrNoRows) {
		return nil, ErrInvoiceNotFound
	} else if err != nil {
		return nil, err
	}
	rows, err := s.db.Query(`SELECT id,purchase_id,invoice_id,installment_number,amount,status,created_at FROM credit_installments WHERE invoice_id=? AND user_id=? ORDER BY id`, invoice, user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Installment{}
	for rows.Next() {
		var v Installment
		if err := rows.Scan(&v.ID, &v.PurchaseID, &v.InvoiceID, &v.Number, &v.Amount, &v.Status, &v.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, v)
	}
	return items, rows.Err()
}

type Payment struct {
	ID             int64  `json:"id"`
	Amount         int64  `json:"amount"`
	PaymentDate    string `json:"payment_date"`
	IdempotencyKey string `json:"idempotency_key"`
	CreatedAt      string `json:"created_at"`
}

type CardPayment struct {
	Payment
	InvoiceID      int64  `json:"invoice_id"`
	InvoiceDueDate string `json:"invoice_due_date"`
}

func (s *Service) CardPayments(user, card int64) ([]CardPayment, error) {
	if _, err := s.GetCard(user, card); err != nil {
		return nil, err
	}
	rows, err := s.db.Query(`SELECT p.id,p.amount,p.payment_date,p.idempotency_key,p.created_at,p.invoice_id,i.due_date FROM credit_effective_payments p JOIN credit_invoices i ON i.id=p.invoice_id AND i.user_id=p.user_id WHERE p.user_id=? AND p.card_id=? AND p.amount>0 ORDER BY p.payment_date DESC,p.id DESC`, user, card)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []CardPayment{}
	for rows.Next() {
		var p CardPayment
		if err = rows.Scan(&p.ID, &p.Amount, &p.PaymentDate, &p.IdempotencyKey, &p.CreatedAt, &p.InvoiceID, &p.InvoiceDueDate); err != nil {
			return nil, err
		}
		items = append(items, p)
	}
	return items, rows.Err()
}

func (s *Service) Payments(user, invoice int64) ([]Payment, error) {
	var exists int
	if err := s.db.QueryRow(`SELECT 1 FROM credit_invoices WHERE user_id=? AND id=?`, user, invoice).Scan(&exists); errors.Is(err, sql.ErrNoRows) {
		return nil, ErrInvoiceNotFound
	} else if err != nil {
		return nil, err
	}
	rows, err := s.db.Query(`SELECT id,amount,payment_date,idempotency_key,created_at FROM credit_effective_payments WHERE invoice_id=? AND user_id=? AND amount>0 ORDER BY id`, invoice, user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Payment{}
	for rows.Next() {
		var v Payment
		if err = rows.Scan(&v.ID, &v.Amount, &v.PaymentDate, &v.IdempotencyKey, &v.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, v)
	}
	return items, rows.Err()
}
