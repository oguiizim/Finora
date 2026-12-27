package recurring

import (
	"database/sql"
	"errors"
	"log"
	"time"

	"github.com/oguiizim/finora/credit"
)

// ProcessDueCardExpenses creates each due occurrence at most once. Missed
// occurrences are retried when the server runs again.
func (s *Service) ProcessDueCardExpenses(now time.Time) error {
	now = businessTime(now)
	rows, err := s.repository.db.Query(`SELECT DISTINCT user_id FROM recurring_expenses WHERE card_id IS NOT NULL AND status='ACTIVE'`)
	if err != nil {
		return err
	}
	var users []int64
	for rows.Next() {
		var user int64
		if err = rows.Scan(&user); err != nil {
			rows.Close()
			return err
		}
		users = append(users, user)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, user := range users {
		if err := s.ProcessDueCardExpensesForUser(user, now); err != nil {
			return err
		}
	}
	return nil
}

// ProcessDueCardExpensesForUser supports an authenticated catch-up without
// exposing or processing another user's subscriptions.
func (s *Service) ProcessDueCardExpensesForUser(user int64, now time.Time) error {
	now = businessTime(now)
	expenses, err := s.repository.List(user)
	if err != nil {
		return err
	}
	for _, e := range expenses {
		if e.CardID == nil || e.Status != Active || (e.Installments != nil && e.PaidInstallments >= *e.Installments) {
			continue
		}
		from := e.StartDate
		if !e.CreatedAt.IsZero() {
			created := time.Date(e.CreatedAt.Year(), e.CreatedAt.Month(), e.CreatedAt.Day(), 0, 0, 0, 0, from.Location())
			if created.After(from) {
				from = created
			}
		}
		var startsOn string
		err = s.repository.db.QueryRow(`SELECT starts_on FROM recurring_card_automation_start WHERE recurring_expense_id=?`, e.ID).Scan(&startsOn)
		if err == nil {
			start, parseErr := time.ParseInLocation("2006-01-02", startsOn, from.Location())
			if parseErr != nil {
				return parseErr
			}
			if start.After(from) {
				from = start
			}
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		end := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, from.Location()).AddDate(0, 0, 1)
		for _, d := range occurrences(e, from, end) {
			var found int
			err = s.repository.db.QueryRow(`SELECT count(*) FROM recurring_expense_payments WHERE recurring_expense_id=? AND occurrence_date=?`, e.ID, d.Format("2006-01-02")).Scan(&found)
			if err != nil {
				return err
			}
			if found > 0 {
				if _, err = s.repository.db.Exec(`DELETE FROM recurring_card_billing_errors WHERE recurring_expense_id=? AND occurrence_date=?`, e.ID, d.Format("2006-01-02")); err != nil {
					return err
				}
				continue
			}
			err = s.pay(user, e.ID, d.Format("2006-01-02"), e.CategoryID, now, true)
			if err != nil && !errors.Is(err, ErrAlreadyPaid) {
				message := "Não foi possível lançar a cobrança automaticamente. Confira o cartão e tente novamente."
				if errors.Is(err, credit.ErrInsufficientLimit) {
					message = "Limite insuficiente para lançar a cobrança no cartão."
				}
				if _, saveErr := s.repository.db.Exec(`INSERT INTO recurring_card_billing_errors(recurring_expense_id,occurrence_date,message) VALUES(?,?,?) ON CONFLICT(recurring_expense_id,occurrence_date) DO UPDATE SET message=excluded.message,updated_at=datetime('now')`, e.ID, d.Format("2006-01-02"), message); saveErr != nil {
					return saveErr
				}
				log.Printf("recurring card occurrence %d on %s: %v", e.ID, d.Format("2006-01-02"), err)
				break
			}
			processed := err == nil
			if _, err = s.repository.db.Exec(`DELETE FROM recurring_card_billing_errors WHERE recurring_expense_id=? AND occurrence_date=?`, e.ID, d.Format("2006-01-02")); err != nil {
				return err
			}
			if processed && e.Installments != nil {
				e.PaidInstallments++
				if e.PaidInstallments >= *e.Installments {
					break
				}
			}
		}
	}
	return nil
}
func businessTime(now time.Time) time.Time {
	loc, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		loc = time.FixedZone("America/Sao_Paulo", -3*60*60)
	}
	return now.In(loc)
}

func (s *Service) StartCardExpenseScheduler() {
	go func() {
		run := func() {
			if err := s.ProcessDueCardExpenses(time.Now()); err != nil {
				log.Printf("recurring card scheduler: %v", err)
			}
		}
		run()
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for range ticker.C {
			run()
		}
	}()
}
