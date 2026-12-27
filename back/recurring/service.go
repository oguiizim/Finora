package recurring

import (
	"errors"
	"strings"
	"time"

	"github.com/oguiizim/finora/credit"
)

type Service struct{ repository *Repository }

func InitService(r *Repository) *Service { return &Service{r} }
func validate(e Expense) error {
	if strings.TrimSpace(e.Name) == "" {
		return errors.New("name is required")
	}
	if e.Amount < 1 {
		return errors.New("amount must be greater than zero")
	}
	if e.Installments != nil && (*e.Installments < 1 || *e.Installments > 10000) {
		return errors.New("installments must be between 1 and 10000")
	}
	if e.PaidInstallments < 0 || (e.Installments == nil && e.PaidInstallments != 0) || (e.Installments != nil && e.PaidInstallments > *e.Installments) {
		return errors.New("invalid paid installments")
	}
	if !e.Frequency.IsValid() {
		return errors.New("invalid frequency")
	}
	if !e.Status.IsValid() {
		return errors.New("invalid status")
	}
	if e.StartDate.IsZero() {
		return errors.New("start_date is required")
	}
	if e.EndDate != nil && e.EndDate.Before(e.StartDate) {
		return errors.New("end_date must be after start_date")
	}
	return nil
}
func (s *Service) Create(user int64, data UpsertExpense) (*Expense, error) {
	e := Expense{UserID: user, Name: strings.TrimSpace(data.Name), Amount: data.Amount, CategoryID: data.CategoryID, CardID: data.CardID, Installments: data.Installments, PaidInstallments: data.PaidInstallments, Frequency: data.Frequency, StartDate: data.StartDate, EndDate: data.EndDate, Status: data.Status}
	if e.Status == "" {
		e.Status = Active
	}
	if err := validate(e); err != nil {
		return nil, err
	}
	return s.repository.Create(e)
}
func (s *Service) List(user int64) ([]Expense, error) { return s.repository.List(user) }
func (s *Service) Update(user, id int64, data UpsertExpense) (*Expense, error) {
	e := Expense{ID: id, UserID: user, Name: strings.TrimSpace(data.Name), Amount: data.Amount, CategoryID: data.CategoryID, CardID: data.CardID, Installments: data.Installments, PaidInstallments: data.PaidInstallments, Frequency: data.Frequency, StartDate: data.StartDate, EndDate: data.EndDate, Status: data.Status}
	if err := validate(e); err != nil {
		return nil, err
	}
	return s.repository.Update(e)
}
func (s *Service) Delete(user, id int64) error { return s.repository.Delete(user, id) }
func (s *Service) Projection(user int64, count int, now time.Time) (*Projection, error) {
	return s.projection(user, count, now, nil)
}

// Simulate follows the exact projection rules while keeping the proposed
// commitment in memory only; no recurring expense is inserted or updated.
func (s *Service) Simulate(user int64, count int, now time.Time, data UpsertExpense) (*Projection, error) {
	fake := Expense{ID: 0, UserID: user, Name: strings.TrimSpace(data.Name), Amount: data.Amount, Installments: data.Installments, PaidInstallments: data.PaidInstallments, Frequency: data.Frequency, StartDate: data.StartDate, EndDate: data.EndDate, Status: Active}
	if err := validate(fake); err != nil {
		return nil, err
	}
	return s.projection(user, count, now, &fake)
}

func (s *Service) projection(user int64, count int, now time.Time, simulated *Expense) (*Projection, error) {
	if count < 1 {
		count = 12
	}
	if count > 36 {
		count = 36
	}
	today := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.Local)
	// Use the last three complete months; the current partial month is excluded.
	historyStart := today.AddDate(0, -3, 0)
	// Re-read transaction values grouped by month is intentionally performed in repository query below.
	rows, err := s.repository.db.Query(`SELECT substr(date,1,7), COALESCE(SUM(amount),0) FROM transactions WHERE user_id=? AND type='INCOME' AND status='PAID' AND financial_role='NORMAL' AND date>=? AND date<? GROUP BY substr(date,1,7)`, user, historyStart.Format("2006-01-02"), today.Format("2006-01-02"))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	sum := int64(0)
	used := 0
	for rows.Next() {
		var m string
		var amount int64
		if err := rows.Scan(&m, &amount); err != nil {
			return nil, err
		}
		sum += amount
		used++
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	avg := int64(0)
	if used > 0 {
		avg = sum / int64(used)
	}
	expenses, err := s.repository.List(user)
	if err != nil {
		return nil, err
	}
	active := 0
	for _, e := range expenses {
		if e.Status == Active {
			active++
		}
	}
	if simulated != nil {
		expenses = append(expenses, *simulated)
	}
	p := &Projection{MonthlyIncomeAverage: avg, HistoricalAverage: avg, MonthsUsed: used, HasIncomeHistory: used > 0, HasExpenseHistory: used > 0, ActiveRecurringCount: active, Months: make([]ProjectionMonth, 0, count)}
	invoiceTotals := map[string]int64{}
	invoiceRows, err := s.repository.db.Query(`SELECT substr(i.due_date,1,7), COALESCE(SUM(x.amount),0)-COALESCE((SELECT SUM(amount) FROM credit_effective_payments p WHERE p.invoice_id=i.id),0)+COALESCE((SELECT SUM(amount) FROM credit_refund_allocations r WHERE r.invoice_id=i.id),0) FROM credit_invoices i LEFT JOIN credit_installments x ON x.invoice_id=i.id AND x.status!='CANCELED' WHERE i.user_id=? GROUP BY i.id`, user)
	if err != nil {
		return nil, err
	}
	for invoiceRows.Next() {
		var month string
		var balance int64
		if err = invoiceRows.Scan(&month, &balance); err != nil {
			invoiceRows.Close()
			return nil, err
		}
		if balance > 0 {
			if month <= today.Format("2006-01") {
				month = today.AddDate(0, 1, 0).Format("2006-01")
			}
			invoiceTotals[month] += balance
		}
	}
	if err = invoiceRows.Err(); err != nil {
		invoiceRows.Close()
		return nil, err
	}
	invoiceRows.Close()
	projected := map[string][]Occurrence{}
	end := today.AddDate(0, count+1, 0)
	for _, e := range expenses {
		if e.Status != Active {
			continue
		}
		remaining := -1
		if e.Installments != nil {
			remaining = *e.Installments - e.PaidInstallments
		}
		var closingDay, dueDay int
		if e.CardID != nil {
			if err := s.repository.db.QueryRow(`SELECT closing_day,due_day FROM credit_cards WHERE id=? AND user_id=?`, *e.CardID, user).Scan(&closingDay, &dueDay); err != nil {
				return nil, err
			}
		}
		for _, d := range occurrences(e, today, end) {
			var recorded int
			if err := s.repository.db.QueryRow(`SELECT count(*) FROM recurring_expense_payments WHERE recurring_expense_id=? AND occurrence_date=?`, e.ID, d.Format("2006-01-02")).Scan(&recorded); err != nil {
				return nil, err
			}
			if recorded > 0 {
				continue
			}
			if remaining == 0 {
				break
			}
			if remaining > 0 {
				remaining--
			}
			due := d
			if e.CardID != nil {
				_, due, err = credit.Cycle(d, closingDay, dueDay, 0)
				if err != nil {
					return nil, err
				}
			}
			key := due.Format("2006-01")
			projected[key] = append(projected[key], Occurrence{e.ID, e.Name, e.Amount, due.Format("2006-01-02")})
		}
	}
	for i := 1; i <= count; i++ {
		month := today.AddDate(0, i, 0)
		key := month.Format("2006-01")
		occ := projected[key]
		if occ == nil {
			occ = []Occurrence{}
		}
		var total int64
		for _, item := range occ {
			total += item.Amount
		}
		p.Months = append(p.Months, ProjectionMonth{Month: key, MonthlyIncomeAverage: avg, HistoricalAverage: avg, InvoiceTotal: invoiceTotals[key], RecurringTotal: total, RemainingAfterRecurring: avg - total - invoiceTotals[key], Occurrences: occ})
	}
	return p, nil
}
func occurrences(e Expense, from, to time.Time) []time.Time {
	out := []time.Time{}
	for index := 0; ; index++ {
		d := occurrenceAt(e.StartDate, e.Frequency, index)
		if !d.Before(to) {
			break
		}
		if e.EndDate != nil && d.After(*e.EndDate) {
			break
		}
		if !d.Before(from) {
			out = append(out, d)
		}
	}
	return out
}

func occurrenceAt(start time.Time, frequency Frequency, index int) time.Time {
	return credit.OccurrenceAt(start, string(frequency), index)
}
func next(d time.Time, f Frequency) time.Time {
	switch f {
	case Weekly:
		return d.AddDate(0, 0, 7)
	case Monthly:
		return addMonthsClamped(d, 1)
	case Quarterly:
		return addMonthsClamped(d, 3)
	case Semiannual:
		return addMonthsClamped(d, 6)
	default:
		return addMonthsClamped(d, 12)
	}
}

func addMonthsClamped(date time.Time, months int) time.Time {
	target := time.Date(date.Year(), date.Month()+time.Month(months), 1, date.Hour(), date.Minute(), date.Second(), date.Nanosecond(), date.Location())
	lastDay := target.AddDate(0, 1, -1).Day()
	day := date.Day()
	if day > lastDay {
		day = lastDay
	}
	return time.Date(target.Year(), target.Month(), day, date.Hour(), date.Minute(), date.Second(), date.Nanosecond(), date.Location())
}
