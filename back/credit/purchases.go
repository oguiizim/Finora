package credit

import (
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/oguiizim/finora/categorymatch"
)

var ErrInsufficientLimit = errors.New("insufficient credit limit")
var ErrClosedInvoice = errors.New("invoice is closed")

type PurchaseInput struct {
	CardID       int64  `json:"card_id"`
	Description  string `json:"description"`
	TotalAmount  int64  `json:"total_amount"`
	Installments int    `json:"installments"`
	PurchaseDate string `json:"purchase_date"`
	CategoryID   *int64 `json:"category_id"`
}

type Limit struct {
	Total     int64 `json:"total"`
	Committed int64 `json:"committed"`
	Available int64 `json:"available"`
}

// The caller must hold the card write lock while using this calculation to
// authorize an operation that changes commitments.
func limitInTx(tx *sql.Tx, user, card int64, today string) (Limit, error) {
	var l Limit
	err := tx.QueryRow(`SELECT credit_limit FROM credit_cards WHERE id=? AND user_id=?`, card, user).Scan(&l.Total)
	if errors.Is(err, sql.ErrNoRows) {
		return l, ErrCardNotFound
	}
	if err != nil {
		return l, err
	}
	var charged, paid, refunded, reserved int64
	if err = tx.QueryRow(`SELECT COALESCE(SUM(amount),0) FROM credit_installments WHERE card_id=? AND user_id=? AND status!='CANCELED'`, card, user).Scan(&charged); err != nil {
		return l, err
	}
	if err = tx.QueryRow(`SELECT COALESCE(SUM(amount),0) FROM credit_effective_payments WHERE card_id=? AND user_id=?`, card, user).Scan(&paid); err != nil {
		return l, err
	}
	if err = tx.QueryRow(`SELECT COALESCE(SUM(refunded_amount),0) FROM credit_refunds WHERE card_id=? AND user_id=?`, card, user).Scan(&refunded); err != nil {
		return l, err
	}
	reservations, err := Reservations(tx, user, card, today)
	if err != nil {
		return l, err
	}
	for _, r := range reservations {
		reserved += r.Amount
	}
	l.Committed = charged - paid + refunded + reserved
	l.Available = l.Total - l.Committed
	return l, nil
}

// LimitInTransaction lets recurring billing enforce the same limit while
// updating its reservation under the card lock.
func LimitInTransaction(tx *sql.Tx, user, card int64, now time.Time) (Limit, error) {
	return limitInTx(tx, user, card, CivilDate(now).Format("2006-01-02"))
}

type Reservation struct {
	ExpenseID int64
	Date      string
	Amount    int64
}

// Reservations returns at most the first unrecorded future occurrence for
// each active recurrence without a pending installment on this card.
func Reservations(tx *sql.Tx, user, card int64, today string) ([]Reservation, error) {
	rows, err := tx.Query(`SELECT e.id,e.amount,e.frequency,e.start_date,e.end_date FROM recurring_expenses e WHERE e.user_id=? AND e.card_id=? AND e.status='ACTIVE' AND (e.end_date IS NULL OR e.end_date>=?) AND (e.installments IS NULL OR e.paid_installments<e.installments) AND NOT EXISTS (SELECT 1 FROM recurring_expense_payments rp JOIN credit_installments x ON x.purchase_id=rp.credit_purchase_id WHERE rp.recurring_expense_id=e.id AND x.user_id=e.user_id AND x.card_id=e.card_id AND x.status='PENDING')`, user, card, today)
	if err != nil {
		return nil, err
	}
	type recurringRow struct {
		id, amount       int64
		frequency, start string
		end              sql.NullString
	}
	items := []recurringRow{}
	for rows.Next() {
		var v recurringRow
		if err = rows.Scan(&v.id, &v.amount, &v.frequency, &v.start, &v.end); err != nil {
			rows.Close()
			return nil, err
		}
		items = append(items, v)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	result := []Reservation{}
	for _, v := range items {
		start, err := time.Parse("2006-01-02", v.start)
		if err != nil {
			return nil, err
		}
		for i := 0; ; i++ {
			d := OccurrenceAt(start, v.frequency, i).Format("2006-01-02")
			if v.end.Valid && d > v.end.String {
				break
			}
			if d < today {
				continue
			}
			var found int
			err = tx.QueryRow(`SELECT 1 FROM recurring_expense_payments WHERE recurring_expense_id=? AND occurrence_date=?`, v.id, d).Scan(&found)
			if errors.Is(err, sql.ErrNoRows) {
				result = append(result, Reservation{ExpenseID: v.id, Date: d, Amount: v.amount})
				break
			}
			if err != nil {
				return nil, err
			}
		}
	}
	return result, nil
}

func (s *Service) Limit(user, card int64, now time.Time) (Limit, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return Limit{}, err
	}
	defer tx.Rollback()
	l, err := limitInTx(tx, user, card, CivilDate(now).Format("2006-01-02"))
	if err != nil {
		return l, err
	}
	return l, tx.Commit()
}

// LockCard acquires the database write lock before checking shared card state.
func LockCard(tx *sql.Tx, user, card int64) error {
	r, err := tx.Exec(`UPDATE credit_cards SET id=id WHERE id=? AND user_id=? AND is_active=1`, card, user)
	if err != nil {
		return err
	}
	n, err := r.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return ErrCardNotFound
	}
	return nil
}

func ledgerCategory(tx *sql.Tx, user int64, category *int64) (int64, error) {
	if category != nil {
		var id int64
		err := tx.QueryRow(`SELECT id FROM categories WHERE id=? AND user_id=?`, *category, user).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return 0, errors.New("category not found")
		}
		return id, err
	}
	var id int64
	err := tx.QueryRow(`SELECT id FROM categories WHERE user_id=? AND `+categorymatch.CreditNameSQL("name")+` ORDER BY CASE WHEN system_key IS NULL THEN 0 ELSE 1 END,id LIMIT 1`, user).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	result, err := tx.Exec(`INSERT INTO categories(user_id,name) VALUES(?,'Cartão de Crédito')`, user)
	if err != nil {
		return 0, err
	}
	return result.LastInsertId()
}

// CreatePurchaseInTx is shared with recurring billing. reservedAmount is the
// reservation being converted to a charge in this same transaction.
func CreatePurchaseInTx(tx *sql.Tx, user int64, input PurchaseInput, now time.Time, reservedAmount int64) (int64, error) {
	if strings.TrimSpace(input.Description) == "" {
		return 0, errors.New("description is required")
	}
	parts, err := Split(input.TotalAmount, input.Installments)
	if err != nil {
		return 0, err
	}
	date, err := time.Parse("2006-01-02", input.PurchaseDate)
	if err != nil || date.Format("2006-01-02") != input.PurchaseDate {
		return 0, errors.New("invalid purchase date")
	}
	if err = LockCard(tx, user, input.CardID); err != nil {
		return 0, err
	}
	today := CivilDate(now).Format("2006-01-02")
	l, err := limitInTx(tx, user, input.CardID, today)
	if err != nil {
		return 0, err
	}
	if input.TotalAmount > l.Available+reservedAmount {
		return 0, ErrInsufficientLimit
	}
	var closingDay, dueDay int
	if err = tx.QueryRow(`SELECT closing_day,due_day FROM credit_cards WHERE id=? AND user_id=?`, input.CardID, user).Scan(&closingDay, &dueDay); err != nil {
		return 0, err
	}
	category, err := ledgerCategory(tx, user, input.CategoryID)
	if err != nil {
		return 0, err
	}
	result, err := tx.Exec(`INSERT INTO transactions(type,name,category_id,user_id,amount,date,status,financial_role) VALUES('EXPENSE',?,?,?,?,?,'PAID','CREDIT_PURCHASE')`, strings.TrimSpace(input.Description), category, user, input.TotalAmount, input.PurchaseDate)
	if err != nil {
		return 0, err
	}
	transactionID, err := result.LastInsertId()
	if err != nil {
		return 0, err
	}
	result, err = tx.Exec(`INSERT INTO credit_purchases(user_id,card_id,description,total_amount,installments,purchase_date,category_id,transaction_id) VALUES(?,?,?,?,?,?,?,?)`, user, input.CardID, strings.TrimSpace(input.Description), input.TotalAmount, input.Installments, input.PurchaseDate, category, transactionID)
	if err != nil {
		return 0, err
	}
	purchaseID, err := result.LastInsertId()
	if err != nil {
		return 0, err
	}
	// Preserve the purchase date, but never put a new charge into a cycle
	// whose closing date has passed. Start at the first eligible cycle.
	billingDate := date
	todayDate, _ := time.Parse("2006-01-02", today)
	if billingDate.Before(todayDate) {
		billingDate = todayDate
	}
	offset := 0
	for i, amount := range parts {
		for {
			closing, due, err := Cycle(billingDate, closingDay, dueDay, offset)
			if err != nil {
				return 0, err
			}
			offset++
			closeDate := closing.Format("2006-01-02")
			_, err = tx.Exec(`INSERT INTO credit_invoices(user_id,card_id,closing_date,due_date) VALUES(?,?,?,?) ON CONFLICT(card_id,closing_date) DO NOTHING`, user, input.CardID, closeDate, due.Format("2006-01-02"))
			if err != nil {
				return 0, err
			}
			var invoiceID int64
			var status string
			if err = tx.QueryRow(`SELECT id,status FROM credit_invoices WHERE card_id=? AND user_id=? AND closing_date=?`, input.CardID, user, closeDate).Scan(&invoiceID, &status); err != nil {
				return 0, err
			}
			if status != "OPEN" {
				// Legacy versions marked an advance-paid invoice PAID before closing.
				if status == "PAID" && closeDate >= today {
					if _, err = tx.Exec(`UPDATE credit_invoices SET status='OPEN',updated_at=datetime('now') WHERE id=? AND user_id=?`, invoiceID, user); err != nil {
						return 0, err
					}
				} else {
					continue
				}
			}
			if _, err = tx.Exec(`INSERT INTO credit_installments(purchase_id,invoice_id,card_id,user_id,installment_number,amount) VALUES(?,?,?,?,?,?)`, purchaseID, invoiceID, input.CardID, user, i+1, amount); err != nil {
				return 0, err
			}
			break
		}
	}
	return purchaseID, nil
}

func (s *Service) CreatePurchase(user int64, input PurchaseInput, now time.Time) (int64, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	id, err := CreatePurchaseInTx(tx, user, input, now, 0)
	if err != nil {
		return 0, err
	}
	if err = tx.Commit(); err != nil {
		return 0, err
	}
	return id, nil
}
