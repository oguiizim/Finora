package recurring

import (
	"database/sql"
	_ "modernc.org/sqlite"
	"testing"
	"time"
)

func paymentSetup(t *testing.T) (*sql.DB, *Service) {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	if _, err = db.Exec(`CREATE TABLE credit_cards (id INTEGER PRIMARY KEY, user_id INTEGER, is_active INTEGER)`); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{`CREATE TABLE categories (id INTEGER PRIMARY KEY,user_id INTEGER)`, `CREATE TABLE transactions (id INTEGER PRIMARY KEY,type TEXT,name TEXT,category_id INTEGER,user_id INTEGER,amount INTEGER,date TEXT,status TEXT,financial_role TEXT DEFAULT 'NORMAL')`, `CREATE TABLE recurring_expenses (id INTEGER PRIMARY KEY,user_id INTEGER,name TEXT,amount INTEGER,category_id INTEGER,frequency TEXT,start_date TEXT,end_date TEXT,status TEXT,created_at TEXT DEFAULT '2026-01-01 00:00:00',updated_at TEXT DEFAULT '2026-01-01 00:00:00',installments INTEGER,paid_installments INTEGER NOT NULL DEFAULT 0,card_id INTEGER)`, `CREATE TABLE recurring_expense_payments (id INTEGER PRIMARY KEY,recurring_expense_id INTEGER,transaction_id INTEGER,credit_purchase_id INTEGER,occurrence_date TEXT,paid_at TEXT,UNIQUE(recurring_expense_id,occurrence_date))`, `INSERT INTO categories VALUES(1,1)`, `INSERT INTO recurring_expenses(id,user_id,name,amount,category_id,frequency,start_date,status) VALUES(1,1,'Conta',100,1,'WEEKLY','2026-05-01','ACTIVE')`} {
		if _, err = db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	return db, InitService(InitRepository(db))
}
func TestPaymentPendingAndValidation(t *testing.T) {
	db, s := paymentSetup(t)
	now := time.Date(2026, 5, 20, 0, 0, 0, 0, time.UTC)
	items, err := s.Pending(1, now)
	if err != nil || len(items) != 5 {
		t.Fatalf("%v %v", items, err)
	}
	if err = s.Pay(1, 1, "2026-05-01", nil, now); err != nil {
		t.Fatal(err)
	}
	if err = s.Pay(1, 1, "2026-05-01", nil, now); err != ErrAlreadyPaid {
		t.Fatalf("duplicate: %v", err)
	}
	items, err = s.Pending(1, now)
	total := int64(0)
	for _, v := range items {
		total += v.Amount
	}
	if err != nil || len(items) != 4 || total != 400 {
		t.Fatalf("%v %v %d", items, err, total)
	}
	var date, status, kind string
	if err = db.QueryRow(`SELECT date,status,type FROM transactions`).Scan(&date, &status, &kind); err != nil || date != "2026-05-20" || status != "PAID" || kind != "EXPENSE" {
		t.Fatal(date, status, kind, err)
	}
	for _, tc := range []struct {
		update, date string
		user         int64
	}{{`UPDATE recurring_expenses SET status='INACTIVE'`, "2026-05-08", 1}, {`UPDATE recurring_expenses SET status='ACTIVE',end_date='2026-05-07'`, "2026-05-08", 1}, {`UPDATE recurring_expenses SET end_date=NULL`, "2026-05-02", 1}, {`SELECT 1`, "2026-05-08", 2}, {`UPDATE recurring_expenses SET category_id=NULL`, "2026-05-08", 1}} {
		if _, err = db.Exec(tc.update); err != nil {
			t.Fatal(err)
		}
		if err = s.Pay(tc.user, 1, tc.date, nil, now); err == nil {
			t.Fatal("expected validation error", tc)
		}
	}
	category := int64(1)
	if err = s.Pay(1, 1, "2026-05-08", &category, now); err != nil {
		t.Fatal(err)
	}
}
func TestPaymentRollback(t *testing.T) {
	for _, target := range []string{"transactions", "recurring_expense_payments"} {
		t.Run(target, func(t *testing.T) {
			db, s := paymentSetup(t)
			if _, err := db.Exec(`CREATE TRIGGER fail BEFORE INSERT ON ` + target + ` BEGIN SELECT RAISE(ABORT,'failure'); END`); err != nil {
				t.Fatal(err)
			}
			if err := s.Pay(1, 1, "2026-05-01", nil, time.Date(2026, 5, 20, 0, 0, 0, 0, time.UTC)); err == nil {
				t.Fatal("expected failure")
			}
			var n int
			db.QueryRow(`SELECT count(*) FROM transactions`).Scan(&n)
			if n != 0 {
				t.Fatal("transaction persisted")
			}
			db.QueryRow(`SELECT count(*) FROM recurring_expense_payments`).Scan(&n)
			if n != 0 {
				t.Fatal("payment persisted")
			}
		})
	}
}
func TestPaymentFrequencies(t *testing.T) {
	for _, f := range []Frequency{Weekly, Monthly, Quarterly, Semiannual, Yearly} {
		t.Run(string(f), func(t *testing.T) {
			db, s := paymentSetup(t)
			db.Exec(`UPDATE recurring_expenses SET frequency=?`, f)
			date := occurrenceAt(time.Date(2026, 5, 1, 0, 0, 0, 0, time.Local), f, 1)
			if err := s.Pay(1, 1, date.Format("2006-01-02"), nil, date); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestInstallmentPaymentsUseOccurrenceNumber(t *testing.T) {
	db, s := paymentSetup(t)
	if _, err := db.Exec(`UPDATE recurring_expenses SET frequency='MONTHLY', start_date='2026-01-31', installments=4, paid_installments=3`); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 4, 20, 0, 0, 0, 0, time.Local)
	items, err := s.Pending(1, now)
	if err != nil || len(items) != 1 || items[0].Date != "2026-04-30" || items[0].InstallmentNumber == nil || *items[0].InstallmentNumber != 4 || items[0].Installments == nil || *items[0].Installments != 4 {
		t.Fatalf("pending: %#v %v", items, err)
	}
	if err = s.Pay(1, 1, "2026-04-30", nil, now); err != nil {
		t.Fatal(err)
	}
	var name, date string
	if err = db.QueryRow(`SELECT name,date FROM transactions`).Scan(&name, &date); err != nil || name != "Conta 4/4" || date != "2026-04-20" {
		t.Fatalf("transaction: %q %q %v", name, date, err)
	}
	may := time.Date(2026, 5, 10, 0, 0, 0, 0, time.Local)
	items, err = s.Pending(1, may)
	if err != nil || len(items) != 0 {
		t.Fatalf("beyond last: %#v %v", items, err)
	}
	if err = s.Pay(1, 1, "2026-05-31", nil, may); err == nil {
		t.Fatal("expected last installment to limit payment")
	}
}
func TestInstallmentWeeklyOutOfOrder(t *testing.T) {
	db, s := paymentSetup(t)
	if _, err := db.Exec(`UPDATE recurring_expenses SET installments=4`); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 5, 20, 0, 0, 0, 0, time.Local)
	if err := s.Pay(1, 1, "2026-05-22", nil, now); err != nil {
		t.Fatal(err)
	}
	if err := s.Pay(1, 1, "2026-05-08", nil, now); err != nil {
		t.Fatal(err)
	}
	var names string
	if err := db.QueryRow(`SELECT group_concat(name, ',') FROM transactions`).Scan(&names); err != nil || names != "Conta 1/4,Conta 2/4" {
		t.Fatalf("%s %v", names, err)
	}
}
func TestInstallmentsPersistAndValidate(t *testing.T) {
	_, s := paymentSetup(t)
	start := time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC)
	n := 4
	data := UpsertExpense{Name: "Moto", Amount: 100, Frequency: Monthly, StartDate: start, Status: Active, Installments: &n}
	item, err := s.Create(1, data)
	if err != nil || item.Installments == nil || *item.Installments != 4 {
		t.Fatalf("create: %#v %v", item, err)
	}
	n = 0
	if _, err = s.Update(1, item.ID, data); err == nil {
		t.Fatal("expected invalid installment count")
	}
	n = 2
	item, err = s.Update(1, item.ID, data)
	if err != nil || item.Installments == nil || *item.Installments != 2 {
		t.Fatalf("update: %#v %v", item, err)
	}
	data.Installments = nil
	item, err = s.Update(1, item.ID, data)
	if err != nil || item.Installments != nil {
		t.Fatalf("remove: %#v %v", item, err)
	}
}

func TestPaidInstallmentsManualAndRollback(t *testing.T) {
	db, s := paymentSetup(t)
	if _, err := db.Exec(`UPDATE recurring_expenses SET frequency='MONTHLY', installments=48, paid_installments=5`); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 5, 20, 0, 0, 0, 0, time.Local)
	items, err := s.Pending(1, now)
	if err != nil || len(items) != 1 || items[0].InstallmentNumber == nil || *items[0].InstallmentNumber != 6 {
		t.Fatalf("pending: %#v %v", items, err)
	}
	if _, err = db.Exec(`CREATE TRIGGER reject_counter BEFORE UPDATE OF paid_installments ON recurring_expenses BEGIN SELECT RAISE(ABORT,'fail'); END`); err != nil {
		t.Fatal(err)
	}
	if err = s.Pay(1, 1, "2026-05-01", nil, now); err == nil {
		t.Fatal("expected counter failure")
	}
	var count, paid int
	db.QueryRow(`SELECT count(*) FROM transactions`).Scan(&count)
	if count != 0 {
		t.Fatal("transaction persisted")
	}
	db.QueryRow(`SELECT count(*) FROM recurring_expense_payments`).Scan(&count)
	if count != 0 {
		t.Fatal("payment persisted")
	}
	db.QueryRow(`SELECT paid_installments FROM recurring_expenses WHERE id=1`).Scan(&paid)
	if paid != 5 {
		t.Fatal(paid)
	}
	if _, err = db.Exec(`DROP TRIGGER reject_counter`); err != nil {
		t.Fatal(err)
	}
	if err = s.Pay(1, 1, "2026-05-01", nil, now); err != nil {
		t.Fatal(err)
	}
	db.QueryRow(`SELECT paid_installments FROM recurring_expenses WHERE id=1`).Scan(&paid)
	if paid != 6 {
		t.Fatal(paid)
	}
	var name string
	db.QueryRow(`SELECT name FROM transactions`).Scan(&name)
	if name != "Conta 6/48" {
		t.Fatal(name)
	}
	next := time.Date(2026, 6, 20, 0, 0, 0, 0, time.Local)
	items, err = s.Pending(1, next)
	if err != nil || len(items) != 1 || items[0].InstallmentNumber == nil || *items[0].InstallmentNumber != 7 {
		t.Fatalf("next: %#v %v", items, err)
	}
}
func TestPaidInstallmentsValidation(t *testing.T) {
	_, s := paymentSetup(t)
	max := 4
	data := UpsertExpense{Name: "Moto", Amount: 100, Frequency: Monthly, StartDate: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), Status: Active, Installments: &max, PaidInstallments: 5}
	if _, err := s.Create(1, data); err == nil {
		t.Fatal("expected invalid count")
	}
	data.PaidInstallments = -1
	if _, err := s.Create(1, data); err == nil {
		t.Fatal("expected negative count error")
	}
	data.PaidInstallments = 3
	item, err := s.Create(1, data)
	if err != nil || item.PaidInstallments != 3 {
		t.Fatalf("%#v %v", item, err)
	}
	data.PaidInstallments = 4
	item, err = s.Update(1, item.ID, data)
	if err != nil || item.PaidInstallments != 4 {
		t.Fatalf("%#v %v", item, err)
	}
}
