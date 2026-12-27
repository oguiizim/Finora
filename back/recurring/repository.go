package recurring

import (
	"database/sql"
	"errors"
	"time"

	"github.com/oguiizim/finora/credit"
)

type Repository struct{ db *sql.DB }

func InitRepository(db *sql.DB) *Repository { return &Repository{db} }

func scan(row interface{ Scan(...any) error }) (*Expense, error) {
	var e Expense
	var start, end sql.NullString
	var created, updated string
	var category, installments, card sql.NullInt64
	err := row.Scan(&e.ID, &e.UserID, &e.Name, &e.Amount, &category, &e.Frequency, &start, &end, &e.Status, &created, &updated, &installments, &e.PaidInstallments, &card)
	if err != nil {
		return nil, err
	}
	if installments.Valid {
		value := int(installments.Int64)
		e.Installments = &value
	}
	if category.Valid {
		e.CategoryID = &category.Int64
	}
	if card.Valid {
		e.CardID = &card.Int64
	}
	parse := func(s string) (time.Time, error) {
		t, err := time.ParseInLocation("2006-01-02 15:04:05", s, time.Local)
		if err != nil {
			t, err = time.ParseInLocation("2006-01-02", s, time.Local)
		}
		return t, err
	}
	if e.StartDate, err = parse(start.String); err != nil {
		return nil, err
	}
	if end.Valid {
		t, err := parse(end.String)
		if err != nil {
			return nil, err
		}
		e.EndDate = &t
	}
	if e.CreatedAt, err = parse(created); err != nil {
		return nil, err
	}
	e.UpdatedAt, err = parse(updated)
	return &e, err
}

const selectExpense = `SELECT id, user_id, name, amount, category_id, frequency, start_date, end_date, status, created_at, updated_at, installments, paid_installments, card_id FROM recurring_expenses`

func (r *Repository) List(user int64) ([]Expense, error) {
	rows, err := r.db.Query(selectExpense+` WHERE user_id = ? ORDER BY amount DESC, id DESC`, user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Expense{}
	for rows.Next() {
		e, err := scan(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, *e)
	}
	return items, rows.Err()
}
func (r *Repository) Get(user, id int64) (*Expense, error) {
	e, err := scan(r.db.QueryRow(selectExpense+` WHERE id=? AND user_id=?`, id, user))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errors.New("recurring expense not found")
	}
	return e, err
}
func (r *Repository) Create(e Expense) (*Expense, error) {
	if e.CardID != nil {
		return r.createForCard(e)
	}
	result, err := r.db.Exec(`INSERT INTO recurring_expenses(user_id,name,amount,category_id,frequency,start_date,end_date,status,installments,paid_installments,card_id) SELECT ?,?,?,?,?,?,?,?,?,?,? WHERE ? IS NULL OR EXISTS (SELECT 1 FROM credit_cards WHERE id=? AND user_id=? AND is_active=1)`, e.UserID, e.Name, e.Amount, e.CategoryID, e.Frequency, e.StartDate.Format("2006-01-02"), dateOrNil(e.EndDate), e.Status, e.Installments, e.PaidInstallments, e.CardID, e.CardID, e.CardID, e.UserID)
	if err != nil {
		return nil, err
	}
	if n, err := result.RowsAffected(); err != nil {
		return nil, err
	} else if n != 1 {
		return nil, errors.New("card not found or inactive")
	}
	id, err := result.LastInsertId()
	if err != nil {
		return nil, err
	}
	return r.Get(e.UserID, id)
}
func (r *Repository) Update(e Expense) (*Expense, error) {
	if e.CardID != nil {
		return r.updateForCard(e)
	}
	result, err := r.db.Exec(`UPDATE recurring_expenses SET name=?,amount=?,category_id=?,frequency=?,start_date=?,end_date=?,status=?,installments=?,paid_installments=?,card_id=?,updated_at=? WHERE id=? AND user_id=? AND (? IS NULL OR EXISTS (SELECT 1 FROM credit_cards WHERE id=? AND user_id=? AND is_active=1)) AND (paid_installments=? OR NOT EXISTS (SELECT 1 FROM recurring_expense_payments WHERE recurring_expense_id=recurring_expenses.id AND credit_purchase_id IS NOT NULL))`, e.Name, e.Amount, e.CategoryID, e.Frequency, e.StartDate.Format("2006-01-02"), dateOrNil(e.EndDate), e.Status, e.Installments, e.PaidInstallments, e.CardID, time.Now().Format("2006-01-02 15:04:05"), e.ID, e.UserID, e.CardID, e.CardID, e.UserID, e.PaidInstallments)
	if err != nil {
		return nil, err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, errors.New("recurring expense not found")
	}
	return r.Get(e.UserID, e.ID)
}

func (r *Repository) createForCard(e Expense) (*Expense, error) {
	tx, err := r.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err = credit.LockCard(tx, e.UserID, *e.CardID); err != nil {
		return nil, err
	}
	result, err := tx.Exec(`INSERT INTO recurring_expenses(user_id,name,amount,category_id,frequency,start_date,end_date,status,installments,paid_installments,card_id) VALUES(?,?,?,?,?,?,?,?,?,?,?)`, e.UserID, e.Name, e.Amount, e.CategoryID, e.Frequency, e.StartDate.Format("2006-01-02"), dateOrNil(e.EndDate), e.Status, e.Installments, e.PaidInstallments, e.CardID)
	if err != nil {
		return nil, err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return nil, err
	}
	e.ID = id
	if err = materializeCurrentCardOccurrence(tx, &e, businessNow(), true); err != nil {
		return nil, err
	}
	limit, err := credit.LimitInTransaction(tx, e.UserID, *e.CardID, businessNow())
	if err != nil {
		return nil, err
	}
	if limit.Available < 0 {
		return nil, credit.ErrInsufficientLimit
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return r.Get(e.UserID, id)
}

func (r *Repository) updateForCard(e Expense) (*Expense, error) {
	tx, err := r.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err = credit.LockCard(tx, e.UserID, *e.CardID); err != nil {
		return nil, err
	}
	var paid, count int
	err = tx.QueryRow(`SELECT paid_installments,(SELECT count(*) FROM recurring_expense_payments WHERE recurring_expense_id=recurring_expenses.id AND (credit_purchase_id IS NOT NULL OR transaction_id IS NOT NULL)) FROM recurring_expenses WHERE id=? AND user_id=?`, e.ID, e.UserID).Scan(&paid, &count)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errors.New("recurring expense not found")
	}
	if err != nil {
		return nil, err
	}
	if count > 0 && paid != e.PaidInstallments {
		return nil, errors.New("paid installments cannot be changed after billing")
	}
	_, err = tx.Exec(`UPDATE recurring_expenses SET name=?,amount=?,category_id=?,frequency=?,start_date=?,end_date=?,status=?,installments=?,paid_installments=?,card_id=?,updated_at=? WHERE id=? AND user_id=?`, e.Name, e.Amount, e.CategoryID, e.Frequency, e.StartDate.Format("2006-01-02"), dateOrNil(e.EndDate), e.Status, e.Installments, e.PaidInstallments, e.CardID, time.Now().Format("2006-01-02 15:04:05"), e.ID, e.UserID)
	if err != nil {
		return nil, err
	}
	if err = materializeCurrentCardOccurrence(tx, &e, businessNow(), false); err != nil {
		return nil, err
	}
	limit, err := credit.LimitInTransaction(tx, e.UserID, *e.CardID, businessNow())
	if err != nil {
		return nil, err
	}
	if limit.Available < 0 {
		return nil, credit.ErrInsufficientLimit
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return r.Get(e.UserID, e.ID)
}

// Delete removes the recurrence and unpaid linked purchases atomically. Purchases
// on invoices with payments or refunds remain as independent financial history.
func (r *Repository) Delete(user, id int64) error {
	tx, err := r.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.Exec(`UPDATE recurring_expenses SET id=id WHERE id=? AND user_id=?`, id, user)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return errors.New("recurring expense not found")
	}
	steps := []struct {
		query string
		args  []any
	}{
		{`CREATE TEMP TABLE recurring_delete_purchases (id INTEGER PRIMARY KEY,card_id INTEGER NOT NULL)`, nil},
		{`CREATE TEMP TABLE recurring_delete_transactions (id INTEGER PRIMARY KEY)`, nil},
		{`CREATE TEMP TABLE recurring_delete_invoices (id INTEGER PRIMARY KEY)`, nil},
		{`INSERT INTO recurring_delete_purchases(id,card_id)
 SELECT DISTINCT p.id,p.card_id FROM credit_purchases p JOIN recurring_expense_payments rp ON rp.credit_purchase_id=p.id
 WHERE rp.recurring_expense_id=? AND p.user_id=?
 AND NOT EXISTS (SELECT 1 FROM credit_refunds r WHERE r.purchase_id=p.id)
 AND NOT EXISTS (SELECT 1 FROM credit_installments x JOIN credit_invoices i ON i.id=x.invoice_id WHERE x.purchase_id=p.id AND (i.status='PAID' OR EXISTS (SELECT 1 FROM credit_effective_payments pay WHERE pay.invoice_id=i.id AND pay.amount>0) OR EXISTS (SELECT 1 FROM credit_refund_allocations ra WHERE ra.invoice_id=i.id)))`, []any{id, user}},
		{`INSERT OR IGNORE INTO recurring_delete_invoices SELECT invoice_id FROM credit_installments WHERE purchase_id IN (SELECT id FROM recurring_delete_purchases)`, nil},
		{`INSERT OR IGNORE INTO recurring_delete_transactions SELECT transaction_id FROM recurring_expense_payments WHERE recurring_expense_id=? AND transaction_id IS NOT NULL`, []any{id}},
		{`INSERT OR IGNORE INTO recurring_delete_transactions SELECT transaction_id FROM credit_purchases WHERE id IN (SELECT id FROM recurring_delete_purchases) AND transaction_id IS NOT NULL`, nil},
		{`INSERT OR IGNORE INTO recurring_delete_transactions SELECT transaction_id FROM credit_purchase_transaction_history WHERE purchase_id IN (SELECT id FROM recurring_delete_purchases)`, nil},
		{`INSERT INTO credit_card_deletion_context(user_id,card_id) SELECT DISTINCT ?,card_id FROM recurring_delete_purchases`, []any{user}},
		{`INSERT INTO credit_card_deletion_transactions(user_id,transaction_id) SELECT ?,id FROM recurring_delete_transactions`, []any{user}},
		{`DELETE FROM recurring_expense_payments WHERE recurring_expense_id=?`, []any{id}},
		{`DELETE FROM credit_payment_purchase_locks WHERE purchase_id IN (SELECT id FROM recurring_delete_purchases)`, nil},
		{`DELETE FROM credit_installments WHERE purchase_id IN (SELECT id FROM recurring_delete_purchases)`, nil},
		{`DELETE FROM credit_purchase_transaction_history WHERE purchase_id IN (SELECT id FROM recurring_delete_purchases)`, nil},
		{`DELETE FROM credit_purchases WHERE id IN (SELECT id FROM recurring_delete_purchases) AND user_id=?`, []any{user}},
		{`DELETE FROM credit_invoices WHERE id IN (SELECT id FROM recurring_delete_invoices) AND user_id=? AND status!='PAID' AND NOT EXISTS (SELECT 1 FROM credit_installments WHERE invoice_id=credit_invoices.id) AND NOT EXISTS (SELECT 1 FROM credit_invoice_payments WHERE invoice_id=credit_invoices.id) AND NOT EXISTS (SELECT 1 FROM credit_refund_allocations WHERE invoice_id=credit_invoices.id)`, []any{user}},
		{`DELETE FROM transactions WHERE user_id=? AND id IN (SELECT id FROM recurring_delete_transactions)`, []any{user}},
		{`DELETE FROM credit_card_deletion_transactions WHERE user_id=? AND transaction_id IN (SELECT id FROM recurring_delete_transactions)`, []any{user}},
		{`DELETE FROM credit_card_deletion_context WHERE user_id=? AND card_id IN (SELECT card_id FROM recurring_delete_purchases)`, []any{user}},
		{`DELETE FROM recurring_expenses WHERE id=? AND user_id=?`, []any{id, user}},
		{`DROP TABLE recurring_delete_transactions`, nil},
		{`DROP TABLE recurring_delete_invoices`, nil},
		{`DROP TABLE recurring_delete_purchases`, nil},
	}
	for _, step := range steps {
		if _, err = tx.Exec(step.query, step.args...); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func dateOrNil(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.Format("2006-01-02")
}
func (r *Repository) MonthlyExpenses(user int64, from, to time.Time) ([]int64, error) {
	rows, err := r.db.Query(`SELECT amount FROM transactions WHERE user_id=? AND type='EXPENSE' AND status='PAID' AND financial_role IN ('NORMAL','CREDIT_PURCHASE') AND date >= ? AND date < ?`, user, from.Format("2006-01-02"), to.Format("2006-01-02"))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var amounts []int64
	for rows.Next() {
		var a int64
		if err := rows.Scan(&a); err != nil {
			return nil, err
		}
		amounts = append(amounts, a)
	}
	return amounts, rows.Err()
}
