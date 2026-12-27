package credit

import (
	"database/sql"
	"errors"
	"strings"
	"time"
)

var ErrPurchaseNotFound = errors.New("purchase not found")
var ErrPurchaseConflict = errors.New("purchase has consolidated payments or invoices")

type Purchase struct {
	ID           int64  `json:"id"`
	CardID       int64  `json:"card_id"`
	Description  string `json:"description"`
	TotalAmount  int64  `json:"total_amount"`
	Installments int    `json:"installments"`
	PurchaseDate string `json:"purchase_date"`
	CategoryID   *int64 `json:"category_id"`
	Status       string `json:"status"`
	CreatedAt    string `json:"created_at"`
	UpdatedAt    string `json:"updated_at"`
}

const purchaseSelect = `SELECT id,card_id,description,total_amount,installments,purchase_date,category_id,status,created_at,updated_at FROM credit_purchases`

func readPurchase(row interface{ Scan(...any) error }) (*Purchase, error) {
	var p Purchase
	var category sql.NullInt64
	err := row.Scan(&p.ID, &p.CardID, &p.Description, &p.TotalAmount, &p.Installments, &p.PurchaseDate, &category, &p.Status, &p.CreatedAt, &p.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrPurchaseNotFound
	}
	if err != nil {
		return nil, err
	}
	if category.Valid {
		p.CategoryID = &category.Int64
	}
	return &p, nil
}
func (s *Service) Purchase(user, id int64) (*Purchase, error) {
	return readPurchase(s.db.QueryRow(purchaseSelect+` WHERE user_id=? AND id=?`, user, id))
}
func (s *Service) Purchases(user, card int64) ([]Purchase, error) {
	if _, err := s.GetCard(user, card); err != nil {
		return nil, err
	}
	rows, err := s.db.Query(purchaseSelect+` WHERE user_id=? AND card_id=? ORDER BY purchase_date DESC,id DESC`, user, card)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Purchase{}
	for rows.Next() {
		p, err := readPurchase(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, *p)
	}
	return items, rows.Err()
}

func (s *Service) CancelPurchase(user, id int64, now time.Time) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var card, transactionID int64
	var status string
	err = tx.QueryRow(`SELECT card_id,transaction_id,status FROM credit_purchases WHERE id=? AND user_id=?`, id, user).Scan(&card, &transactionID, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrPurchaseNotFound
	}
	if err != nil {
		return err
	}
	if err = LockCard(tx, user, card); err != nil {
		return err
	}
	if status != "ACTIVE" {
		return ErrPurchaseConflict
	}
	rows, err := tx.Query(`SELECT id,invoice_id,amount FROM credit_installments WHERE purchase_id=? AND status!='CANCELED'`, id)
	if err != nil {
		return err
	}
	type installmentRow struct{ id, invoice, amount int64 }
	parts := []installmentRow{}
	for rows.Next() {
		var v installmentRow
		if err = rows.Scan(&v.id, &v.invoice, &v.amount); err != nil {
			rows.Close()
			return err
		}
		parts = append(parts, v)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, p := range parts {
		var paid, refunded, earlier int64
		if err = tx.QueryRow(`SELECT COALESCE(SUM(amount),0) FROM credit_effective_payments WHERE invoice_id=?`, p.invoice).Scan(&paid); err != nil {
			return err
		}
		if err = tx.QueryRow(`SELECT COALESCE(SUM(amount),0) FROM credit_refund_allocations WHERE invoice_id=?`, p.invoice).Scan(&refunded); err != nil {
			return err
		}
		if err = tx.QueryRow(`SELECT COALESCE(SUM(amount),0) FROM credit_installments WHERE invoice_id=? AND id<? AND status!='CANCELED'`, p.invoice, p.id).Scan(&earlier); err != nil {
			return err
		}
		if paid-refunded > earlier {
			return ErrPurchaseConflict
		}
	}
	if _, err = tx.Exec(`UPDATE credit_installments SET status='CANCELED' WHERE purchase_id=? AND user_id=? AND status='PENDING'`, id, user); err != nil {
		return err
	}
	if _, err = tx.Exec(`UPDATE credit_purchases SET status='CANCELED',updated_at=datetime('now') WHERE id=? AND user_id=?`, id, user); err != nil {
		return err
	}
	if _, err = tx.Exec(`UPDATE transactions SET status='CANCELLED',updated_at=datetime('now') WHERE id=? AND user_id=? AND financial_role='CREDIT_PURCHASE'`, transactionID, user); err != nil {
		return err
	}
	for _, p := range parts {
		if err = syncInvoiceTx(tx, user, p.invoice, now); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// UpdatePurchase rewrites only unconsolidated, unpaid installments. The old
// ledger entry is retained as cancelled, and the replacement remains atomic.
func (s *Service) UpdatePurchase(user, id int64, input PurchaseInput, now time.Time) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var card, oldTransaction int64
	var status string
	err = tx.QueryRow(`SELECT card_id,transaction_id,status FROM credit_purchases WHERE id=? AND user_id=?`, id, user).Scan(&card, &oldTransaction, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrPurchaseNotFound
	}
	if err != nil {
		return err
	}
	if err = LockCard(tx, user, card); err != nil {
		return err
	}
	if status != "ACTIVE" {
		return ErrPurchaseConflict
	}
	var consolidated int
	err = tx.QueryRow(`SELECT count(*) FROM credit_installments x JOIN credit_invoices i ON i.id=x.invoice_id WHERE x.purchase_id=? AND (i.closing_date<? OR EXISTS (SELECT 1 FROM credit_payment_purchase_locks l JOIN credit_effective_payments p ON p.id=l.payment_id WHERE l.purchase_id=x.purchase_id AND p.amount>0))`, id, CivilDate(now).Format("2006-01-02")).Scan(&consolidated)
	if err != nil {
		return err
	}
	if consolidated > 0 {
		if err = updateConsolidatedMetadata(tx, user, id, oldTransaction, input); err != nil {
			return err
		}
		return tx.Commit()
	}
	if err = tx.QueryRow(`SELECT count(*) FROM recurring_expense_payments WHERE credit_purchase_id=?`, id).Scan(&consolidated); err != nil {
		return err
	}
	if consolidated > 0 {
		if err = updateConsolidatedMetadata(tx, user, id, oldTransaction, input); err != nil {
			return err
		}
		return tx.Commit()
	}
	if _, err = tx.Exec(`UPDATE credit_invoices SET status='OPEN',updated_at=datetime('now') WHERE id IN (SELECT invoice_id FROM credit_installments WHERE purchase_id=?) AND user_id=? AND closing_date>=? AND status!='OPEN'`, id, user, CivilDate(now).Format("2006-01-02")); err != nil {
		return err
	}
	if _, err = tx.Exec(`DELETE FROM credit_installments WHERE purchase_id=? AND user_id=?`, id, user); err != nil {
		return err
	}
	if _, err = tx.Exec(`UPDATE transactions SET status='CANCELLED',updated_at=datetime('now') WHERE id=? AND user_id=?`, oldTransaction, user); err != nil {
		return err
	}
	input.CardID = card
	replacement, err := CreatePurchaseInTx(tx, user, input, now, 0)
	if err != nil {
		return err
	}
	var transactionID int64
	if err = tx.QueryRow(`SELECT transaction_id FROM credit_purchases WHERE id=? AND user_id=?`, replacement, user).Scan(&transactionID); err != nil {
		return err
	}
	if _, err = tx.Exec(`UPDATE credit_installments SET purchase_id=? WHERE purchase_id=? AND user_id=?`, id, replacement, user); err != nil {
		return err
	}
	if _, err = tx.Exec(`DELETE FROM credit_purchases WHERE id=? AND user_id=?`, replacement, user); err != nil {
		return err
	}
	if _, err = tx.Exec(`UPDATE credit_purchases SET description=?,total_amount=?,installments=?,purchase_date=?,category_id=?,transaction_id=?,updated_at=datetime('now') WHERE id=? AND user_id=?`, input.Description, input.TotalAmount, input.Installments, input.PurchaseDate, input.CategoryID, transactionID, id, user); err != nil {
		return err
	}
	return tx.Commit()
}

// Preserve invoice allocations and the original immutable ledger when a paid
// purchase's description or category changes.
func updateConsolidatedMetadata(tx *sql.Tx, user, id, oldTransaction int64, input PurchaseInput) error {
	var amount int64
	var installments int
	var date string
	var oldCategory int64
	err := tx.QueryRow(`SELECT p.total_amount,p.installments,p.purchase_date,t.category_id FROM credit_purchases p JOIN transactions t ON t.id=p.transaction_id AND t.user_id=p.user_id WHERE p.id=? AND p.user_id=?`, id, user).Scan(&amount, &installments, &date, &oldCategory)
	if err != nil {
		return err
	}
	if amount != input.TotalAmount || installments != input.Installments || date != input.PurchaseDate {
		return ErrPurchaseConflict
	}
	name := strings.TrimSpace(input.Description)
	if name == "" {
		return errors.New("description is required")
	}
	category, err := ledgerCategory(tx, user, input.CategoryID)
	if err != nil {
		return err
	}
	transactionID := oldTransaction
	if category != oldCategory {
		if _, err = tx.Exec(`UPDATE transactions SET status='CANCELLED',updated_at=datetime('now') WHERE id=? AND user_id=?`, oldTransaction, user); err != nil {
			return err
		}
		result, err := tx.Exec(`INSERT INTO transactions(type,name,category_id,user_id,amount,date,status,financial_role) VALUES('EXPENSE',?,?,?,?,?,'PAID','CREDIT_PURCHASE')`, name, category, user, amount, date)
		if err != nil {
			return err
		}
		transactionID, err = result.LastInsertId()
		if err != nil {
			return err
		}
	} else if _, err = tx.Exec(`UPDATE transactions SET name=?,updated_at=datetime('now') WHERE id=? AND user_id=?`, name, oldTransaction, user); err != nil {
		return err
	}
	_, err = tx.Exec(`UPDATE credit_purchases SET description=?,category_id=?,transaction_id=?,updated_at=datetime('now') WHERE id=? AND user_id=?`, name, category, transactionID, id, user)
	return err
}
