package credit

import (
	"database/sql"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/oguiizim/finora/database"
)

func TestConcurrentPurchasesCannotExceedLimit(t *testing.T) {
	t.Setenv("DIRECTORY", filepath.Join("..", "_sql"))
	dsn := "file:" + filepath.ToSlash(filepath.Join(t.TempDir(), "concurrency.db")) + "?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(5)
	if err = database.ExecMigrations(db, "test"); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO users(id,nome,senha) VALUES(1,'one','x'); INSERT INTO credit_cards(id,user_id,name,credit_limit,closing_day,due_day) VALUES(1,1,'card',1000,10,17)`); err != nil {
		t.Fatal(err)
	}
	s := NewService(db)
	now := time.Date(2026, 1, 5, 15, 0, 0, 0, time.UTC)
	start := make(chan struct{})
	results := make(chan error, 2)
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, err := s.CreatePurchase(1, PurchaseInput{CardID: 1, Description: "Concurrent", TotalAmount: 700, Installments: 1, PurchaseDate: "2026-01-05"}, now)
			results <- err
		}()
	}
	close(start)
	wg.Wait()
	close(results)
	success := 0
	for err := range results {
		if err == nil {
			success++
		}
	}
	if success != 1 {
		t.Fatalf("successful purchases = %d", success)
	}
	l, err := s.Limit(1, 1, now)
	if err != nil || l.Committed != 700 {
		t.Fatalf("limit %+v %v", l, err)
	}
}

func TestConcurrentPaymentsCannotOverpay(t *testing.T) {
	t.Setenv("DIRECTORY", filepath.Join("..", "_sql"))
	dsn := "file:" + filepath.ToSlash(filepath.Join(t.TempDir(), "payments.db")) + "?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(5)
	if err = database.ExecMigrations(db, "test"); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO users(id,nome,senha) VALUES(1,'one','x'); INSERT INTO credit_cards(id,user_id,name,credit_limit,closing_day,due_day) VALUES(1,1,'card',1000,10,17)`); err != nil {
		t.Fatal(err)
	}
	s := NewService(db)
	now := time.Date(2026, 1, 5, 15, 0, 0, 0, time.UTC)
	if _, err = s.CreatePurchase(1, PurchaseInput{CardID: 1, Description: "Purchase", TotalAmount: 600, Installments: 1, PurchaseDate: "2026-01-05"}, now); err != nil {
		t.Fatal(err)
	}
	var invoice int64
	if err = db.QueryRow(`SELECT id FROM credit_invoices`).Scan(&invoice); err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	results := make(chan error, 2)
	var wg sync.WaitGroup
	for _, key := range []string{"one", "two"} {
		wg.Add(1)
		go func(key string) {
			defer wg.Done()
			<-start
			_, err := s.PayInvoice(1, invoice, PaymentInput{Amount: 400, PaymentDate: "2026-01-06", IdempotencyKey: key})
			results <- err
		}(key)
	}
	close(start)
	wg.Wait()
	close(results)
	success := 0
	for err := range results {
		if err == nil {
			success++
		}
	}
	if success != 1 {
		t.Fatalf("successful payments = %d", success)
	}
	var total int64
	if err = db.QueryRow(`SELECT COALESCE(SUM(amount),0) FROM credit_invoice_payments`).Scan(&total); err != nil || total != 400 {
		t.Fatalf("total %d: %v", total, err)
	}
}

func TestConcurrentLimitEditAndPurchasePreserveLimit(t *testing.T) {
	t.Setenv("DIRECTORY", filepath.Join("..", "_sql"))
	dsn := "file:" + filepath.ToSlash(filepath.Join(t.TempDir(), "limit.db")) + "?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(5)
	if err = database.ExecMigrations(db, "test"); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO users(id,nome,senha) VALUES(1,'one','x'); INSERT INTO credit_cards(id,user_id,name,credit_limit,closing_day,due_day) VALUES(1,1,'card',1000,10,17)`); err != nil {
		t.Fatal(err)
	}
	s := NewService(db)
	now := time.Now()
	start := make(chan struct{})
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		<-start
		_, _ = s.CreatePurchase(1, PurchaseInput{CardID: 1, Description: "Concurrent", TotalAmount: 700, Installments: 1, PurchaseDate: CivilDate(now).Format("2006-01-02")}, now)
	}()
	go func() {
		defer wg.Done()
		<-start
		_, _ = s.UpdateCard(1, 1, CardInput{Name: "card", CreditLimit: 500, ClosingDay: 10, DueDay: 17})
	}()
	close(start)
	wg.Wait()
	l, err := s.Limit(1, 1, now)
	if err != nil {
		t.Fatal(err)
	}
	if l.Committed > l.Total {
		t.Fatalf("commitment exceeds limit: %+v", l)
	}
}
