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
	for _, q := range []string{`CREATE TABLE categories (id INTEGER PRIMARY KEY,user_id INTEGER)`, `CREATE TABLE transactions (id INTEGER PRIMARY KEY,type TEXT,name TEXT,category_id INTEGER,user_id INTEGER,amount INTEGER,date TEXT,status TEXT)`, `CREATE TABLE recurring_expenses (id INTEGER PRIMARY KEY,user_id INTEGER,name TEXT,amount INTEGER,category_id INTEGER,frequency TEXT,start_date TEXT,end_date TEXT,status TEXT,created_at TEXT DEFAULT '2026-01-01 00:00:00',updated_at TEXT DEFAULT '2026-01-01 00:00:00')`, `CREATE TABLE recurring_expense_payments (id INTEGER PRIMARY KEY,recurring_expense_id INTEGER,transaction_id INTEGER,occurrence_date TEXT,paid_at TEXT,UNIQUE(recurring_expense_id,occurrence_date))`, `INSERT INTO categories VALUES(1,1)`, `INSERT INTO recurring_expenses(id,user_id,name,amount,category_id,frequency,start_date,status) VALUES(1,1,'Conta',100,1,'WEEKLY','2026-05-01','ACTIVE')`} {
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
