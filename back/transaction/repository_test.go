package transaction

import (
	"database/sql"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

func TestFinancialRolesSeparateExpenseAndCash(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	_, err = db.Exec(`CREATE TABLE transactions (id INTEGER PRIMARY KEY, user_id INTEGER, type TEXT, amount INTEGER, status TEXT, financial_role TEXT, name TEXT, category_id INTEGER, date TEXT, updated_at TEXT);
		INSERT INTO transactions VALUES (1,1,'INCOME',1000,'PAID','NORMAL','salary',1,'2026-01-01','');
		INSERT INTO transactions VALUES (2,1,'EXPENSE',100,'PAID','NORMAL','cash',1,'2026-01-01','');
		INSERT INTO transactions VALUES (3,1,'EXPENSE',300,'PAID','CREDIT_PURCHASE','purchase',1,'2026-01-01','');
		INSERT INTO transactions VALUES (4,1,'EXPENSE',80,'PAID','INVOICE_PAYMENT','payment',1,'2026-01-01','');
		INSERT INTO transactions VALUES (5,2,'EXPENSE',900,'PAID','NORMAL','other user',1,'2026-01-01','');`)
	if err != nil {
		t.Fatal(err)
	}
	r := InitRepository(db)
	s, err := r.Summary(1)
	if err != nil || s.Income != 1000 || s.Expense != 180 || s.Balance != 820 {
		t.Fatalf("summary=%+v err=%v", s, err)
	}
	if err := r.Delete(1, 4); err == nil {
		t.Fatal("invoice payment was editable through transaction endpoint")
	}
	_, err = db.Exec(`CREATE TABLE categories(id INTEGER, user_id INTEGER)`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = r.Update(Transaction{ID: 3, UserID: 1, Type: Expense, CategoryID: 1, Name: "changed", Amount: 1, Date: time.Now(), Status: Paid, UpdatedAt: time.Now()})
	if err == nil {
		t.Fatal("credit purchase was editable through transaction endpoint")
	}
}
