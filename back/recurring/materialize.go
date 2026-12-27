package recurring

import (
	"database/sql"
	"time"

	"github.com/oguiizim/finora/credit"
)

// materializeCurrentCardOccurrence is called while the card and recurrence are
// locked, so saving the recurrence and its current charge succeeds atomically.
func materializeCurrentCardOccurrence(tx *sql.Tx, e *Expense, now time.Time, creating bool) error {
	if e.CardID == nil || e.Status != Active || (e.Installments != nil && e.PaidInstallments >= *e.Installments) {
		return nil
	}
	now = businessTime(now)
	start := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, e.StartDate.Location())
	dates := occurrences(*e, start, start.AddDate(0, 1, 0))
	if len(dates) == 0 {
		if e.Installments != nil || e.EndDate != nil {
			return nil
		}
		end := start.AddDate(2, 0, 0)
		if e.StartDate.After(end) {
			end = e.StartDate.AddDate(0, 1, 0)
		}
		dates = occurrences(*e, start, end)
		if len(dates) == 0 {
			return nil
		}
	}
	selected := dates[0]
	today := now.Format("2006-01-02")
	for _, date := range dates {
		if date.Format("2006-01-02") <= today {
			selected = date
		} else {
			break
		}
	}
	start = time.Date(selected.Year(), selected.Month(), 1, 0, 0, 0, 0, selected.Location())
	var recorded int
	if err := tx.QueryRow(`SELECT count(*) FROM recurring_expense_payments WHERE recurring_expense_id=? AND occurrence_date>=? AND occurrence_date<?`, e.ID, start.Format("2006-01-02"), start.AddDate(0, 1, 0).Format("2006-01-02")).Scan(&recorded); err != nil {
		return err
	}
	if recorded > 0 {
		return nil
	}
	date := selected.Format("2006-01-02")
	if creating && date <= today {
		var closingDay, dueDay int
		if err := tx.QueryRow(`SELECT closing_day,due_day FROM credit_cards WHERE id=? AND user_id=?`, *e.CardID, e.UserID).Scan(&closingDay, &dueDay); err != nil {
			return err
		}
		closing, _, err := credit.Cycle(selected, closingDay, dueDay, 0)
		if err != nil {
			return err
		}
		if closing.Format("2006-01-02") < today {
			// Record the skipped occurrence so edits cannot create it later.
			_, err = tx.Exec(`INSERT INTO recurring_expense_payments(recurring_expense_id,occurrence_date,paid_at) VALUES(?,?,?)`, e.ID, date, now.UTC().Format("2006-01-02 15:04:05"))
			return err
		}
	}
	reserved := int64(0)
	reservations, err := credit.Reservations(tx, e.UserID, *e.CardID, today)
	if err != nil {
		return err
	}
	for _, r := range reservations {
		if r.ExpenseID == e.ID && r.Date == date {
			reserved = r.Amount
			break
		}
	}
	purchase, err := credit.CreatePurchaseInTx(tx, e.UserID, credit.PurchaseInput{CardID: *e.CardID, Description: e.Name, TotalAmount: e.Amount, Installments: 1, PurchaseDate: date, CategoryID: e.CategoryID}, now, reserved)
	if err != nil {
		return err
	}
	if _, err = tx.Exec(`INSERT INTO recurring_expense_payments(recurring_expense_id,credit_purchase_id,occurrence_date,paid_at) VALUES(?,?,?,?)`, e.ID, purchase, date, now.UTC().Format("2006-01-02 15:04:05")); err != nil {
		return err
	}
	return incrementPaidInstallments(tx, e, e.UserID, e.ID)
}
