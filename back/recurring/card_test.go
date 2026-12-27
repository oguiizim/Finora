package recurring

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/oguiizim/finora/credit"
	"github.com/oguiizim/finora/database"
)

func TestCardOccurrenceReservesThenCreatesPurchase(t *testing.T) {
	t.Setenv("DIRECTORY", filepath.Join("..", "_sql"))
	db, err := sql.Open("sqlite", "file::memory:?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err = database.ExecMigrations(db, "test"); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO users(id,nome,senha) VALUES (1,'one','x'),(2,'two','x'); INSERT INTO credit_cards(id,user_id,name,credit_limit,closing_day,due_day) VALUES (1,1,'card',1000,10,17)`); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 1, 5, 12, 0, 0, 0, time.UTC)
	card := int64(1)
	s := InitService(InitRepository(db))
	if _, err = db.Exec(`INSERT INTO recurring_expenses(id,user_id,name,amount,frequency,start_date,status,installments,card_id) VALUES(1,1,'Monthly',200,'MONTHLY','2026-01-05','ACTIVE',1,1)`); err != nil {
		t.Fatal(err)
	}
	e, err := s.repository.Get(1, 1)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Create(2, UpsertExpense{Name: "Other", Amount: 1, CardID: &card, Frequency: Monthly, StartDate: now, Status: Active}); err == nil {
		t.Fatal("cross user card accepted")
	}
	cs := credit.NewService(db)
	l, err := cs.Limit(1, card, now)
	if err != nil || l.Committed != 200 {
		t.Fatalf("before: %+v %v", l, err)
	}
	if err = s.Pay(1, e.ID, "2026-01-05", nil, now); err != nil {
		t.Fatal(err)
	}
	if err = s.Pay(1, e.ID, "2026-01-05", nil, now); err == nil {
		t.Fatal("duplicate accepted")
	}
	l, err = cs.Limit(1, card, now)
	if err != nil || l.Committed != 200 {
		t.Fatalf("after: %+v %v", l, err)
	}
	projection, err := s.Projection(1, 2, now)
	if err != nil {
		t.Fatal(err)
	}
	if projection.Months[0].Month != "2026-02" || projection.Months[0].InvoiceTotal != 200 || projection.Months[0].RecurringTotal != 0 {
		t.Fatalf("invoice counted twice: %+v", projection.Months[0])
	}
	if _, err = db.Exec(`INSERT INTO recurring_expenses(user_id,name,amount,frequency,start_date,status,card_id) VALUES(1,'Academia',150,'MONTHLY','2026-01-05','ACTIVE',1)`); err != nil {
		t.Fatal(err)
	}
	l, err = cs.Limit(1, card, now)
	if err != nil || l.Committed != 350 {
		t.Fatalf("indefinite reservation: %+v %v", l, err)
	}
	projection, err = s.Projection(1, 2, now)
	if err != nil || projection.Months[0].RecurringTotal != 150 || projection.Months[1].RecurringTotal != 150 {
		t.Fatalf("indefinite projection: %+v %v", projection, err)
	}
	var count int
	if err = db.QueryRow(`SELECT count(*) FROM transactions WHERE financial_role='INVOICE_PAYMENT'`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("cash movement %d %v", count, err)
	}
}

func TestAutomaticCardOccurrenceRunsOnceOnDueDate(t *testing.T) {
	t.Setenv("DIRECTORY", filepath.Join("..", "_sql"))
	db, err := sql.Open("sqlite", "file::memory:?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err = database.ExecMigrations(db, "test"); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO users(id,nome,senha) VALUES(1,'one','x'); INSERT INTO categories(id,user_id,name) VALUES(1,1,'Assinaturas'); INSERT INTO credit_cards(id,user_id,name,credit_limit,closing_day,due_day) VALUES(1,1,'card',1000,10,17); INSERT INTO recurring_expenses(id,user_id,name,amount,category_id,frequency,start_date,status,card_id,created_at) VALUES(1,1,'YouTube',100,1,'MONTHLY','2026-01-07','ACTIVE',1,'2026-01-01 00:00:00')`); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`UPDATE recurring_card_automation_start SET starts_on='2026-01-01' WHERE recurring_expense_id=1`); err != nil {
		t.Fatal(err)
	}
	s := InitService(InitRepository(db))
	if err = s.ProcessDueCardExpenses(time.Date(2026, 1, 6, 15, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	var before int
	if err = db.QueryRow(`SELECT count(*) FROM credit_purchases`).Scan(&before); err != nil || before != 0 {
		t.Fatalf("before due: %d %v", before, err)
	}
	for _, date := range []time.Time{time.Date(2026, 1, 7, 15, 0, 0, 0, time.UTC), time.Date(2026, 1, 7, 16, 0, 0, 0, time.UTC)} {
		if err = s.ProcessDueCardExpenses(date); err != nil {
			t.Fatal(err)
		}
	}
	var purchases int
	if err = db.QueryRow(`SELECT count(*) FROM credit_purchases WHERE user_id=1`).Scan(&purchases); err != nil || purchases != 1 {
		t.Fatalf("purchases %d %v", purchases, err)
	}
	var category int
	if err = db.QueryRow(`SELECT category_id FROM credit_purchases`).Scan(&category); err != nil || category != 1 {
		t.Fatalf("category %d %v", category, err)
	}
}

func TestDeleteRecurringPreservesPaidInvoicesAndRemovesUnpaidPurchases(t *testing.T) {
	t.Setenv("DIRECTORY", filepath.Join("..", "_sql"))
	db, err := sql.Open("sqlite", "file::memory:?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err = database.ExecMigrations(db, "test"); err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`INSERT INTO users(id,nome,senha) VALUES(1,'one','x'),(2,'two','x');
 INSERT INTO categories(id,user_id,name) VALUES(1,1,'cat');
 INSERT INTO credit_cards(id,user_id,name,credit_limit,closing_day,due_day) VALUES(1,1,'card',10000,10,17);
 INSERT INTO recurring_expenses(id,user_id,name,amount,category_id,frequency,start_date,status,card_id) VALUES(1,1,'Gym',100,1,'MONTHLY','2026-01-01','ACTIVE',1);
 INSERT INTO transactions(id,user_id,type,name,category_id,amount,date,status,financial_role) VALUES
 (1,1,'EXPENSE','Gym',1,100,'2026-01-01','PAID','CREDIT_PURCHASE'),(2,1,'EXPENSE','Gym',1,100,'2026-02-01','PAID','CREDIT_PURCHASE'),(3,1,'EXPENSE','Gym',1,100,'2026-03-01','PAID','CREDIT_PURCHASE'),
 (4,1,'EXPENSE','Payment',1,100,'2026-01-05','PAID','INVOICE_PAYMENT'),(5,1,'EXPENSE','Payment',1,50,'2026-02-05','PAID','INVOICE_PAYMENT');
 INSERT INTO credit_purchases(id,user_id,card_id,description,total_amount,installments,purchase_date,category_id,transaction_id) VALUES
 (1,1,1,'Gym',100,1,'2026-01-01',1,1),(2,1,1,'Gym',100,1,'2026-02-01',1,2),(3,1,1,'Gym',100,1,'2026-03-01',1,3);
 INSERT INTO credit_invoices(id,user_id,card_id,closing_date,due_date,status) VALUES(1,1,1,'2026-01-10','2026-01-17','OPEN'),(2,1,1,'2026-02-10','2026-02-17','OPEN'),(3,1,1,'2026-03-10','2026-03-17','OPEN');
 INSERT INTO credit_installments(id,purchase_id,invoice_id,card_id,user_id,installment_number,amount) VALUES(1,1,1,1,1,1,100),(2,2,2,1,1,1,100),(3,3,3,1,1,1,100);
 INSERT INTO credit_invoice_payments(id,user_id,card_id,invoice_id,transaction_id,amount,payment_date,idempotency_key) VALUES(1,1,1,1,4,100,'2026-01-05','one'),(2,1,1,2,5,50,'2026-02-05','two');
 UPDATE credit_invoices SET status='PAID' WHERE id=1;
 INSERT INTO recurring_expense_payments(recurring_expense_id,credit_purchase_id,occurrence_date) VALUES(1,1,'2026-01-01'),(1,2,'2026-02-01'),(1,3,'2026-03-01');`)
	if err != nil {
		t.Fatal(err)
	}
	s := InitService(InitRepository(db))
	if err = s.Delete(2, 1); err == nil {
		t.Fatal("cross-user deletion accepted")
	}
	if err = s.Delete(1, 1); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		q    string
		want int
	}{
		{`SELECT count(*) FROM recurring_expenses`, 0}, {`SELECT count(*) FROM recurring_expense_payments`, 0},
		{`SELECT count(*) FROM credit_purchases WHERE id IN (1,2)`, 2}, {`SELECT count(*) FROM credit_purchases WHERE id=3`, 0},
		{`SELECT count(*) FROM credit_invoices WHERE id IN (1,2)`, 2}, {`SELECT count(*) FROM credit_invoices WHERE id=3`, 0},
		{`SELECT count(*) FROM credit_invoice_payments`, 2}, {`SELECT count(*) FROM transactions WHERE id=3`, 0},
	} {
		var got int
		if err = db.QueryRow(tc.q).Scan(&got); err != nil || got != tc.want {
			t.Fatalf("%s = %d want %d: %v", tc.q, got, tc.want, err)
		}
	}
}

func TestSavingCardRecurringCreatesCurrentChargeOnce(t *testing.T) {
	t.Setenv("DIRECTORY", filepath.Join("..", "_sql"))
	db, err := sql.Open("sqlite", "file::memory:?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err = database.ExecMigrations(db, "test"); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO users(id,nome,senha) VALUES(1,'one','x'); INSERT INTO categories(id,user_id,name) VALUES(1,1,'cat'); INSERT INTO credit_cards(id,user_id,name,credit_limit,closing_day,due_day) VALUES(1,1,'card',10000,31,17)`); err != nil {
		t.Fatal(err)
	}
	now := businessNow()
	month := time.Date(now.Year(), now.Month(), 1, 12, 0, 0, 0, now.Location())
	card := int64(1)
	category := int64(1)
	n := 3
	s := InitService(InitRepository(db))
	input := UpsertExpense{Name: "Finite", Amount: 100, CategoryID: &category, CardID: &card, Installments: &n, Frequency: Monthly, StartDate: month.AddDate(0, -1, 0), Status: Active}
	created, err := s.Create(1, input)
	if err != nil {
		t.Fatal(err)
	}
	if created.PaidInstallments != 1 {
		t.Fatalf("paid installments: %d", created.PaidInstallments)
	}
	input.PaidInstallments = created.PaidInstallments
	if _, err = s.Update(1, created.ID, input); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Create(1, UpsertExpense{Name: "Indefinite", Amount: 150, CategoryID: &category, CardID: &card, Frequency: Monthly, StartDate: month, Status: Active}); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Create(1, UpsertExpense{Name: "Future", Amount: 100, CategoryID: &category, CardID: &card, Installments: &n, Frequency: Monthly, StartDate: month.AddDate(0, 1, 0), Status: Active}); err != nil {
		t.Fatal(err)
	}
	var nrows int
	if err = db.QueryRow(`SELECT count(*) FROM credit_purchases`).Scan(&nrows); err != nil || nrows != 2 {
		t.Fatalf("purchases %d: %v", nrows, err)
	}
	if _, err = s.Create(1, UpsertExpense{Name: "Future indefinite", Amount: 100, CategoryID: &category, CardID: &card, Frequency: Monthly, StartDate: month.AddDate(0, 1, 0), Status: Active}); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow(`SELECT count(*) FROM credit_purchases`).Scan(&nrows); err != nil || nrows != 3 {
		t.Fatalf("future indefinite: %d %v", nrows, err)
	}
	if err = db.QueryRow(`SELECT count(*) FROM recurring_expense_payments WHERE recurring_expense_id=?`, created.ID).Scan(&nrows); err != nil || nrows != 1 {
		t.Fatalf("duplicates %d: %v", nrows, err)
	}
	if _, err = db.Exec(`INSERT INTO credit_cards(id,user_id,name,credit_limit,closing_day,due_day) VALUES(2,1,'small',150,31,17)`); err != nil {
		t.Fatal(err)
	}
	small := int64(2)
	if _, err = s.Create(1, UpsertExpense{Name: "Insufficient", Amount: 100, CategoryID: &category, CardID: &small, Frequency: Monthly, StartDate: month, Status: Active}); err != credit.ErrInsufficientLimit {
		t.Fatalf("insufficient limit: %v", err)
	}
	if err = db.QueryRow(`SELECT count(*) FROM recurring_expenses WHERE name='Insufficient'`).Scan(&nrows); err != nil || nrows != 0 {
		t.Fatalf("rollback: %d %v", nrows, err)
	}
	var date string
	if err = db.QueryRow(`SELECT occurrence_date FROM recurring_expense_payments WHERE recurring_expense_id=?`, created.ID).Scan(&date); err != nil || date[:7] != month.Format("2006-01") {
		t.Fatalf("date %s: %v", date, err)
	}
}

func TestCreationSkipsOnlyOccurrencesInClosedCycles(t *testing.T) {
	t.Setenv("DIRECTORY", filepath.Join("..", "_sql"))
	db, err := sql.Open("sqlite", "file::memory:?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err = database.ExecMigrations(db, "test"); err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`INSERT INTO users(id,nome,senha) VALUES(1,'u','x'); INSERT INTO categories(id,user_id,name) VALUES(1,1,'Assinaturas'); INSERT INTO credit_cards(id,user_id,name,credit_limit,closing_day,due_day) VALUES(1,1,'card',1000,12,20);
 INSERT INTO recurring_expenses(id,user_id,name,amount,category_id,frequency,start_date,status,card_id) VALUES(1,1,'Anterior',100,1,'MONTHLY','2026-12-07','ACTIVE',1),(2,1,'Atual',100,1,'MONTHLY','2026-12-13','ACTIVE',1),(3,1,'Edicao',100,1,'MONTHLY','2026-12-07','ACTIVE',1)`)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 14, 15, 0, 0, 0, time.UTC)
	repo := InitRepository(db)
	for _, tc := range []struct {
		id       int64
		creating bool
	}{{1, true}, {2, true}, {3, false}} {
		e, err := repo.Get(1, tc.id)
		if err != nil {
			t.Fatal(err)
		}
		tx, err := db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		if err = materializeCurrentCardOccurrence(tx, e, now, tc.creating); err != nil {
			tx.Rollback()
			t.Fatal(err)
		}
		if err = tx.Commit(); err != nil {
			t.Fatal(err)
		}
	}
	var skipped, purchases int
	if err = db.QueryRow(`SELECT count(*) FROM recurring_expense_payments WHERE recurring_expense_id=1 AND occurrence_date='2026-12-07' AND credit_purchase_id IS NULL`).Scan(&skipped); err != nil || skipped != 1 {
		t.Fatalf("skipped=%d err=%v", skipped, err)
	}
	if err = db.QueryRow(`SELECT count(*) FROM credit_purchases`).Scan(&purchases); err != nil || purchases != 2 {
		t.Fatalf("purchases=%d err=%v", purchases, err)
	}
	// Editing a skipped recurrence must not recreate the historical occurrence.
	e, err := repo.Get(1, 1)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if err = materializeCurrentCardOccurrence(tx, e, now, false); err != nil {
		tx.Rollback()
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow(`SELECT count(*) FROM credit_purchases`).Scan(&purchases); err != nil || purchases != 2 {
		t.Fatalf("purchases after edit=%d err=%v", purchases, err)
	}
	if _, err = db.Exec(`UPDATE recurring_expenses SET status='INACTIVE' WHERE id IN (2,3); UPDATE recurring_expenses SET created_at='2026-12-14 12:00:00' WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	if err = InitService(repo).ProcessDueCardExpensesForUser(1, time.Date(2027, 1, 7, 15, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	var next int
	if err = db.QueryRow(`SELECT count(*) FROM recurring_expense_payments WHERE recurring_expense_id=1 AND occurrence_date='2027-01-07' AND credit_purchase_id IS NOT NULL`).Scan(&next); err != nil || next != 1 {
		t.Fatalf("next occurrence=%d err=%v", next, err)
	}
}

func TestProjectionCarriesOverdueInvoicesToNextMonth(t *testing.T) {
	t.Setenv("DIRECTORY", filepath.Join("..", "_sql"))
	db, err := sql.Open("sqlite", "file::memory:?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err = database.ExecMigrations(db, "test"); err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`INSERT INTO users(id,nome,senha) VALUES(1,'u','x'); INSERT INTO categories(id,user_id,name) VALUES(1,1,'cat'); INSERT INTO credit_cards(id,user_id,name,credit_limit,closing_day,due_day) VALUES(1,1,'card',1000,10,17); INSERT INTO transactions(id,user_id,type,name,category_id,amount,date,status,financial_role) VALUES(1,1,'EXPENSE','p',1,300,'2026-11-01','PAID','CREDIT_PURCHASE'),(2,1,'EXPENSE','pay',1,100,'2026-11-05','PAID','INVOICE_PAYMENT'),(3,1,'INCOME','salary',1,1000,'2026-11-01','PAID','NORMAL'); INSERT INTO credit_purchases(id,user_id,card_id,description,total_amount,installments,purchase_date,category_id,transaction_id) VALUES(1,1,1,'p',300,1,'2026-11-01',1,1); INSERT INTO credit_invoices(id,user_id,card_id,closing_date,due_date,status) VALUES(1,1,1,'2026-11-10','2026-11-17','OPEN'); INSERT INTO credit_installments(id,purchase_id,invoice_id,card_id,user_id,installment_number,amount) VALUES(1,1,1,1,1,1,300); INSERT INTO credit_invoice_payments(id,user_id,card_id,invoice_id,transaction_id,amount,payment_date,idempotency_key) VALUES(1,1,1,1,2,100,'2026-11-05','key');`)
	if err != nil {
		t.Fatal(err)
	}
	p, err := InitService(InitRepository(db)).Projection(1, 2, time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if p.Months[0].Month != "2027-01" || p.Months[0].InvoiceTotal != 200 || p.Months[0].RemainingAfterRecurring != 800 {
		t.Fatalf("projection %+v", p.Months[0])
	}
}

func TestAutomaticBillingFailureIsVisibleAndClearsOnRetry(t *testing.T) {
	t.Setenv("DIRECTORY", filepath.Join("..", "_sql"))
	db, err := sql.Open("sqlite", "file::memory:?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err = database.ExecMigrations(db, "test"); err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`INSERT INTO users(id,nome,senha) VALUES(1,'u','x'); INSERT INTO categories(id,user_id,name) VALUES(1,1,'cat'); INSERT INTO credit_cards(id,user_id,name,credit_limit,closing_day,due_day) VALUES(1,1,'card',100,10,17); INSERT INTO recurring_expenses(id,user_id,name,amount,category_id,frequency,start_date,status,card_id,created_at) VALUES(1,1,'Mensal',150,1,'MONTHLY','2026-01-07','ACTIVE',1,'2026-01-01 00:00:00'); UPDATE recurring_card_automation_start SET starts_on='2026-01-01' WHERE recurring_expense_id=1;`)
	if err != nil {
		t.Fatal(err)
	}
	s := InitService(InitRepository(db))
	now := time.Date(2026, 1, 7, 15, 0, 0, 0, time.UTC)
	if err = s.ProcessDueCardExpenses(now); err != nil {
		t.Fatal(err)
	}
	var count int
	if err = db.QueryRow(`SELECT count(*) FROM recurring_card_billing_errors WHERE recurring_expense_id=1`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("warning %d %v", count, err)
	}
	if _, err = db.Exec(`UPDATE credit_cards SET credit_limit=1000 WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	if err = s.ProcessDueCardExpenses(now); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow(`SELECT count(*) FROM recurring_card_billing_errors`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("warning after retry %d %v", count, err)
	}
	if err = db.QueryRow(`SELECT count(*) FROM credit_purchases`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("purchases %d %v", count, err)
	}
}
