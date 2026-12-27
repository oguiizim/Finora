package recurring

import (
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"time"

	"github.com/oguiizim/finora/credit"
)

// businessNow uses the application's Brazilian civil date independently of server timezone.
func businessNow() time.Time {
	loc, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		loc = time.FixedZone("America/Sao_Paulo", -3*60*60)
	}
	return time.Now().In(loc)
}

type PendingOccurrence struct {
	ID                int64  `json:"id"`
	Name              string `json:"name"`
	Amount            int64  `json:"amount"`
	CategoryID        *int64 `json:"category_id"`
	Date              string `json:"date"`
	InstallmentNumber *int   `json:"installment_number,omitempty"`
	Installments      *int   `json:"installments,omitempty"`
}

func (s *Service) Pending(user int64, now time.Time) ([]PendingOccurrence, error) {
	expenses, err := s.repository.List(user)
	if err != nil {
		return nil, err
	}
	from := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.Local)
	to := from.AddDate(0, 1, 0)
	rows, err := s.repository.db.Query(`SELECT p.recurring_expense_id, p.occurrence_date FROM recurring_expense_payments p JOIN recurring_expenses e ON e.id=p.recurring_expense_id WHERE e.user_id=? AND p.occurrence_date>=? AND p.occurrence_date<?`, user, from.Format("2006-01-02"), to.Format("2006-01-02"))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	paid := map[string]bool{}
	for rows.Next() {
		var id int64
		var date string
		if err := rows.Scan(&id, &date); err != nil {
			return nil, err
		}
		paid[key(id, date)] = true
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	result := []PendingOccurrence{}
	for _, e := range expenses {
		if e.Status != Active || (e.Installments != nil && e.PaidInstallments >= *e.Installments) {
			continue
		}
		pendingCount := 0
		for _, d := range occurrences(e, from, to) {
			date := d.Format("2006-01-02")
			if !paid[key(e.ID, date)] {
				if e.Installments != nil && pendingCount >= *e.Installments-e.PaidInstallments {
					break
				}
				pendingCount++
				item := PendingOccurrence{ID: e.ID, Name: e.Name, Amount: e.Amount, CategoryID: e.CategoryID, Date: date, Installments: e.Installments}
				if e.Installments != nil {
					number := e.PaidInstallments + 1
					item.InstallmentNumber = &number
				}
				result = append(result, item)
			}
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Date < result[j].Date })
	return result, nil
}

func key(id int64, date string) string { return strconv.FormatInt(id, 10) + ":" + date }

var ErrAlreadyPaid = errors.New("occurrence already accounted for")

func (s *Service) Pay(user, id int64, date string, categoryID *int64, now time.Time) error {
	return s.pay(user, id, date, categoryID, now, false)
}

func (s *Service) pay(user, id int64, date string, categoryID *int64, now time.Time, automatic bool) error {
	occurrence, err := time.ParseInLocation("2006-01-02", date, time.Local)
	if err != nil || occurrence.Format("2006-01-02") != date {
		return errors.New("invalid occurrence date")
	}
	if !automatic && (occurrence.Year() != now.Year() || occurrence.Month() != now.Month()) {
		return errors.New("occurrence must be in the current month")
	}
	tx, err := s.repository.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	e, err := scan(tx.QueryRow(selectExpense+` WHERE id=? AND user_id=?`, id, user))
	if errors.Is(err, sql.ErrNoRows) {
		return errors.New("recurring expense not found")
	}
	if err != nil {
		return err
	}
	if e.Status != Active {
		return errors.New("recurring expense is inactive")
	}
	if e.Installments != nil && e.PaidInstallments >= *e.Installments {
		return errors.New("all installments paid")
	}
	matches := occurrences(*e, occurrence, occurrence.AddDate(0, 0, 1))
	if len(matches) != 1 || matches[0].Format("2006-01-02") != date {
		return errors.New("invalid occurrence for recurring expense")
	}
	var exists int
	err = tx.QueryRow(`SELECT 1 FROM recurring_expense_payments WHERE recurring_expense_id=? AND occurrence_date=?`, id, date).Scan(&exists)
	if err == nil {
		return ErrAlreadyPaid
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if e.CategoryID != nil {
		categoryID = e.CategoryID
	}
	if e.CardID != nil {
		reserved := int64(0)
		reservations, err := credit.Reservations(tx, user, *e.CardID, credit.CivilDate(now).Format("2006-01-02"))
		if err != nil {
			return err
		}
		for _, r := range reservations {
			if r.ExpenseID == id && r.Date == date {
				reserved = r.Amount
				break
			}
		}
		purchaseID, err := credit.CreatePurchaseInTx(tx, user, credit.PurchaseInput{CardID: *e.CardID, Description: e.Name, TotalAmount: e.Amount, Installments: 1, PurchaseDate: date, CategoryID: categoryID}, now, reserved)
		if err != nil {
			return err
		}
		_, err = tx.Exec(`INSERT INTO recurring_expense_payments (recurring_expense_id,credit_purchase_id,occurrence_date,paid_at) VALUES (?,?,?,?)`, id, purchaseID, date, now.UTC().Format("2006-01-02 15:04:05"))
		if err != nil {
			return err
		}
		if err = incrementPaidInstallments(tx, e, user, id); err != nil {
			return err
		}
		return tx.Commit()
	}
	if categoryID == nil || *categoryID < 1 {
		return errors.New("a valid category is required")
	}
	name := e.Name
	if e.Installments != nil {
		index := e.PaidInstallments + 1
		name = fmt.Sprintf("%s %d/%d", e.Name, index, *e.Installments)
	}
	result, err := tx.Exec(`INSERT INTO transactions (type,name,category_id,user_id,amount,date,status) SELECT 'EXPENSE',?,?,?,?,?,'PAID' WHERE EXISTS (SELECT 1 FROM categories WHERE id=? AND user_id=?)`, name, *categoryID, user, e.Amount, now.Format("2006-01-02"), *categoryID, user)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected != 1 {
		return errors.New("a valid category is required")
	}
	transactionID, err := result.LastInsertId()
	if err != nil {
		return err
	}
	_, err = tx.Exec(`INSERT INTO recurring_expense_payments (recurring_expense_id,transaction_id,occurrence_date,paid_at) VALUES (?,?,?,?)`, id, transactionID, date, now.UTC().Format("2006-01-02 15:04:05"))
	if err != nil {
		return err
	}
	if err = incrementPaidInstallments(tx, e, user, id); err != nil {
		return err
	}
	return tx.Commit()
}

func incrementPaidInstallments(tx *sql.Tx, e *Expense, user, id int64) error {
	if e.Installments != nil {
		result, err := tx.Exec(`UPDATE recurring_expenses SET paid_installments=paid_installments+1, updated_at=datetime('now') WHERE id=? AND user_id=? AND paid_installments=? AND paid_installments<installments`, id, user, e.PaidInstallments)
		if err != nil {
			return err
		}
		count, err := result.RowsAffected()
		if err != nil {
			return err
		}
		if count != 1 {
			return errors.New("installment count changed")
		}
	}
	return nil
}
