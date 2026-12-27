package credit

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/oguiizim/finora/category"
	"github.com/oguiizim/finora/database"
	"github.com/oguiizim/finora/transaction"
)

func creditDB(t *testing.T) *sql.DB {
	t.Helper()
	t.Setenv("DIRECTORY", filepath.Join("..", "_sql"))
	db, err := sql.Open("sqlite", "file::memory:?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	if err = database.ExecMigrations(db, "test"); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO users(id,nome,senha) VALUES (1,'one','x'),(2,'two','x'); INSERT INTO credit_cards(user_id,name,credit_limit,closing_day,due_day) VALUES (1,'one',1000,10,17)`); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestCreditCategoryReuseAndLegacyVisibility(t *testing.T) {
	db := creditDB(t)
	if _, err := db.Exec(`INSERT INTO categories(id,user_id,name) VALUES(20,1,'Cartão'); INSERT INTO categories(id,user_id,name,system_key) VALUES(21,1,'Cartão de crédito','credit'); INSERT INTO transactions(type,name,category_id,user_id,amount,date,status,financial_role) VALUES('EXPENSE','Old',21,1,100,'2026-01-01','PAID','CREDIT_PURCHASE')`); err != nil {
		t.Fatal(err)
	}
	categories, err := category.InitRepository(db).GetAll(1)
	if err != nil {
		t.Fatal(err)
	}
	if len(*categories) != 1 || (*categories)[0].ID != 20 {
		t.Fatalf("categories %+v", categories)
	}
	items, err := transaction.InitRepository(db).GetAll(1)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].CategoryID != 20 {
		t.Fatalf("legacy entry %+v", items)
	}
	now := time.Now()
	_, err = NewService(db).CreatePurchase(1, PurchaseInput{CardID: 1, Description: "New", TotalAmount: 100, Installments: 1, PurchaseDate: CivilDate(now).Format("2006-01-02")}, now)
	if err != nil {
		t.Fatal(err)
	}
	var categoryID int64
	if err = db.QueryRow(`SELECT category_id FROM transactions WHERE name='New'`).Scan(&categoryID); err != nil || categoryID != 20 {
		t.Fatalf("category %d: %v", categoryID, err)
	}
}

func TestPurchaseAtomicAndLimit(t *testing.T) {
	db := creditDB(t)
	s := NewService(db)
	now := time.Date(2026, 1, 5, 15, 0, 0, 0, time.UTC)
	input := PurchaseInput{CardID: 1, Description: "Compra", TotalAmount: 601, Installments: 3, PurchaseDate: "2026-01-05"}
	id, err := s.CreatePurchase(1, input, now)
	if err != nil {
		t.Fatal(err)
	}
	var count int
	var sum int64
	if err = db.QueryRow(`SELECT COUNT(*),SUM(amount) FROM credit_installments WHERE purchase_id=?`, id).Scan(&count, &sum); err != nil || count != 3 || sum != 601 {
		t.Fatalf("count=%d sum=%d err=%v", count, sum, err)
	}
	l, err := s.Limit(1, 1, now)
	if err != nil || l.Committed != 601 || l.Available != 399 {
		t.Fatalf("limit=%+v err=%v", l, err)
	}
	if _, err = s.CreatePurchase(2, input, now); err == nil {
		t.Fatal("other user could use card")
	}
	if _, err = s.CreatePurchase(1, PurchaseInput{CardID: 1, Description: "Excesso", TotalAmount: 400, Installments: 1, PurchaseDate: "2026-01-05"}, now); err != ErrInsufficientLimit {
		t.Fatalf("limit: %v", err)
	}
	if _, err = db.Exec(`CREATE TRIGGER fail_installment BEFORE INSERT ON credit_installments BEGIN SELECT RAISE(ABORT,'test'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err = s.CreatePurchase(1, PurchaseInput{CardID: 1, Description: "Falha", TotalAmount: 1, Installments: 1, PurchaseDate: "2026-01-05"}, now); err == nil {
		t.Fatal("expected failure")
	}
	if err = db.QueryRow(`SELECT count(*) FROM transactions WHERE name='Falha'`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("rollback count=%d err=%v", count, err)
	}
}

func TestInvoicePaymentsAreAtomicAndIdempotent(t *testing.T) {
	db := creditDB(t)
	s := NewService(db)
	now := time.Date(2026, 1, 5, 15, 0, 0, 0, time.UTC)
	_, err := s.CreatePurchase(1, PurchaseInput{CardID: 1, Description: "Compra", TotalAmount: 600, Installments: 1, PurchaseDate: "2026-01-05"}, now)
	if err != nil {
		t.Fatal(err)
	}
	var invoice int64
	if err = db.QueryRow(`SELECT id FROM credit_invoices`).Scan(&invoice); err != nil {
		t.Fatal(err)
	}
	input := PaymentInput{Amount: 200, PaymentDate: "2026-01-05", IdempotencyKey: "a"}
	id, err := s.PayInvoice(1, invoice, input)
	if err != nil {
		t.Fatal(err)
	}
	again, err := s.PayInvoice(1, invoice, input)
	if err != nil || again != id {
		t.Fatalf("idempotency: %d %v", again, err)
	}
	input.Amount = 500
	if _, err = s.PayInvoice(1, invoice, input); err != ErrPaymentConflict {
		t.Fatalf("same key different amount: %v", err)
	}
	input.IdempotencyKey = "b"
	if _, err = s.PayInvoice(1, invoice, input); err != ErrPaymentConflict {
		t.Fatalf("overpayment: %v", err)
	}
	l, err := s.Limit(1, 1, now)
	if err != nil || l.Available != 600 {
		t.Fatalf("limit=%+v err=%v", l, err)
	}
	input.Amount = 400
	if _, err = s.PayInvoice(1, invoice, input); err != nil {
		t.Fatal(err)
	}
	var status string
	var count int
	if err = db.QueryRow(`SELECT status FROM credit_invoices WHERE id=?`, invoice).Scan(&status); err != nil || status != "PAID" {
		t.Fatalf("status %s %v", status, err)
	}
	if err = db.QueryRow(`SELECT count(*) FROM credit_installments WHERE invoice_id=? AND status='PAID'`, invoice).Scan(&count); err != nil || count != 1 {
		t.Fatalf("installments %d %v", count, err)
	}
	if _, err = s.PayInvoice(2, invoice, input); err != ErrInvoiceNotFound {
		t.Fatalf("cross user: %v", err)
	}
	if err = db.QueryRow(`SELECT count(*) FROM transactions WHERE financial_role='INVOICE_PAYMENT'`).Scan(&count); err != nil || count != 2 {
		t.Fatalf("payments %d %v", count, err)
	}
	if err = s.DeactivateCard(1, 1); err != nil {
		t.Fatal(err)
	}
	duplicate, err := s.PayInvoice(1, invoice, PaymentInput{Amount: 200, PaymentDate: "2026-01-05", IdempotencyKey: "a"})
	if err != nil || duplicate != id {
		t.Fatalf("retry after deactivation: %d %v", duplicate, err)
	}
}

func TestRefundPreservesPaidHistory(t *testing.T) {
	db := creditDB(t)
	s := NewService(db)
	now := time.Date(2026, 1, 5, 15, 0, 0, 0, time.UTC)
	first, err := s.CreatePurchase(1, PurchaseInput{CardID: 1, Description: "First", TotalAmount: 200, Installments: 1, PurchaseDate: "2026-01-05"}, now)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.CreatePurchase(1, PurchaseInput{CardID: 1, Description: "Second", TotalAmount: 400, Installments: 1, PurchaseDate: "2026-01-05"}, now)
	if err != nil {
		t.Fatal(err)
	}
	var invoice int64
	if err = db.QueryRow(`SELECT id FROM credit_invoices`).Scan(&invoice); err != nil {
		t.Fatal(err)
	}
	if _, err = s.PayInvoice(1, invoice, PaymentInput{Amount: 250, PaymentDate: "2026-01-05", IdempotencyKey: "payment"}); err != nil {
		t.Fatal(err)
	}
	if err = s.CancelPurchase(1, first, now); err != ErrPurchaseConflict {
		t.Fatalf("simple cancel after payment: %v", err)
	}
	input := RefundInput{RefundDate: "2026-01-07", IdempotencyKey: "refund"}
	id, err := s.RefundPurchase(1, first, input)
	if err != nil {
		t.Fatal(err)
	}
	again, err := s.RefundPurchase(1, first, input)
	if err != nil || again != id {
		t.Fatalf("idempotency %d %v", again, err)
	}
	var amount int64
	if err = db.QueryRow(`SELECT refunded_amount FROM credit_refunds WHERE id=?`, id).Scan(&amount); err != nil || amount != 200 {
		t.Fatalf("refund %d %v", amount, err)
	}
	v, err := s.Invoice(1, invoice, now)
	if err != nil || v.Total != 400 || v.Paid != 50 || v.Balance != 350 {
		t.Fatalf("invoice %+v %v", v, err)
	}
	l, err := s.Limit(1, 1, now)
	if err != nil || l.Committed != 350 {
		t.Fatalf("limit %+v %v", l, err)
	}
	summary, err := transaction.InitRepository(db).Summary(1)
	if err != nil || summary.Income != 0 || summary.Expense != 250 || summary.Balance != -50 {
		t.Fatalf("summary %+v %v", summary, err)
	}
	if _, err = s.RefundPurchase(2, first, input); err != ErrPurchaseNotFound {
		t.Fatalf("cross user %v", err)
	}
}

func TestUpdateAndCancelUnpaidPurchase(t *testing.T) {
	db := creditDB(t)
	s := NewService(db)
	now := time.Date(2026, 1, 5, 15, 0, 0, 0, time.UTC)
	p := PurchaseInput{CardID: 1, Description: "Initial", TotalAmount: 600, Installments: 3, PurchaseDate: "2026-01-05"}
	id, err := s.CreatePurchase(1, p, now)
	if err != nil {
		t.Fatal(err)
	}
	p.Description = "Updated"
	p.TotalAmount = 300
	p.Installments = 2
	if err = s.UpdatePurchase(1, id, p, now); err != nil {
		t.Fatal(err)
	}
	var count int
	var total int64
	if err = db.QueryRow(`SELECT count(*),sum(amount) FROM credit_installments WHERE purchase_id=?`, id).Scan(&count, &total); err != nil || count != 2 || total != 300 {
		t.Fatalf("installments %d %d %v", count, total, err)
	}
	if err = s.CancelPurchase(1, id, now); err != nil {
		t.Fatal(err)
	}
	l, err := s.Limit(1, 1, now)
	if err != nil || l.Available != 1000 {
		t.Fatalf("limit %+v %v", l, err)
	}
	if err = s.CancelPurchase(1, id, now); err != ErrPurchaseConflict {
		t.Fatalf("duplicate cancel: %v", err)
	}
}

func TestUpdateAfterPaymentIsRejected(t *testing.T) {
	db := creditDB(t)
	s := NewService(db)
	now := time.Date(2026, 1, 5, 15, 0, 0, 0, time.UTC)
	p := PurchaseInput{CardID: 1, Description: "Initial", TotalAmount: 100, Installments: 1, PurchaseDate: "2026-01-05"}
	id, err := s.CreatePurchase(1, p, now)
	if err != nil {
		t.Fatal(err)
	}
	var invoice int64
	if err = db.QueryRow(`SELECT id FROM credit_invoices`).Scan(&invoice); err != nil {
		t.Fatal(err)
	}
	if _, err = s.PayInvoice(1, invoice, PaymentInput{Amount: 50, PaymentDate: "2026-01-05", IdempotencyKey: "key"}); err != nil {
		t.Fatal(err)
	}
	p.TotalAmount = 50
	if err = s.UpdatePurchase(1, id, p, now); err != ErrPurchaseConflict {
		t.Fatalf("update paid invoice: %v", err)
	}
	v, err := s.Purchase(1, id)
	if err != nil || v.TotalAmount != 100 {
		t.Fatalf("purchase %+v %v", v, err)
	}
}

func TestCancelUnpaidPurchaseOnPartiallyPaidInvoice(t *testing.T) {
	db := creditDB(t)
	s := NewService(db)
	now := time.Date(2026, 1, 5, 15, 0, 0, 0, time.UTC)
	for _, item := range []struct {
		name   string
		amount int64
	}{{"Paid first", 200}, {"Unpaid second", 400}} {
		if _, err := s.CreatePurchase(1, PurchaseInput{CardID: 1, Description: item.name, TotalAmount: item.amount, Installments: 1, PurchaseDate: "2026-01-05"}, now); err != nil {
			t.Fatal(err)
		}
	}
	var invoice int64
	if err := db.QueryRow(`SELECT id FROM credit_invoices`).Scan(&invoice); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PayInvoice(1, invoice, PaymentInput{Amount: 200, PaymentDate: "2026-01-05", IdempotencyKey: "payment"}); err != nil {
		t.Fatal(err)
	}
	if err := s.CancelPurchase(1, 2, now); err != nil {
		t.Fatal(err)
	}
	v, err := s.Invoice(1, invoice, now)
	if err != nil || v.Balance != 0 || v.Status != "OPEN" {
		t.Fatalf("invoice %+v %v", v, err)
	}
	var status string
	if err = db.QueryRow(`SELECT status FROM credit_installments WHERE purchase_id=1`).Scan(&status); err != nil || status != "PAID" {
		t.Fatalf("status %q %v", status, err)
	}
}

func TestReservationStopsAtLastOccurrenceAndDoesNotRepeatChargedDate(t *testing.T) {
	db := creditDB(t)
	s := NewService(db)
	now := time.Date(2026, 1, 5, 15, 0, 0, 0, time.UTC)
	_, err := db.Exec(`INSERT INTO recurring_expenses(id,user_id,name,amount,frequency,start_date,end_date,status,card_id) VALUES(1,1,'subscription',200,'MONTHLY','2026-01-05','2026-01-05','ACTIVE',1)`)
	if err != nil {
		t.Fatal(err)
	}
	l, err := s.Limit(1, 1, now)
	if err != nil || l.Committed != 200 {
		t.Fatalf("initial %+v %v", l, err)
	}
	if _, err = db.Exec(`INSERT INTO recurring_expense_payments(recurring_expense_id,occurrence_date) VALUES(1,'2026-01-05')`); err != nil {
		t.Fatal(err)
	}
	l, err = s.Limit(1, 1, now)
	if err != nil || l.Committed != 0 {
		t.Fatalf("already generated %+v %v", l, err)
	}
}

func TestRecurringReservationDoesNotDuplicatePendingPurchase(t *testing.T) {
	db := creditDB(t)
	s := NewService(db)
	now := time.Date(2026, 1, 5, 15, 0, 0, 0, time.UTC)
	if _, err := db.Exec(`UPDATE credit_cards SET credit_limit=50000 WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	gym, err := s.CreatePurchase(1, PurchaseInput{CardID: 1, Description: "Academia", TotalAmount: 16990, Installments: 1, PurchaseDate: "2026-01-05"}, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.CreatePurchase(1, PurchaseInput{CardID: 1, Description: "Capa", TotalAmount: 6500, Installments: 1, PurchaseDate: "2026-01-05"}, now); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO recurring_expenses(id,user_id,name,amount,frequency,start_date,status,card_id) VALUES (1,1,'Academia',16990,'MONTHLY','2026-01-05','ACTIVE',1),(2,1,'Outro',1690,'MONTHLY','2026-01-07','ACTIVE',1); INSERT INTO recurring_expense_payments(recurring_expense_id,credit_purchase_id,occurrence_date) VALUES(1,?,'2026-01-05')`, gym); err != nil {
		t.Fatal(err)
	}
	check := func(committed, available int64) {
		t.Helper()
		l, err := s.Limit(1, 1, now)
		if err != nil || l.Committed != committed || l.Available != available {
			t.Fatalf("limit %+v, want committed=%d available=%d: %v", l, committed, available, err)
		}
	}
	// The pending gym charge is counted once; a separate future recurrence is reserved.
	check(25180, 24820)
	if _, err = s.payInvoiceAt(1, 1, PaymentInput{Amount: 5000, PaymentDate: "2026-01-05", IdempotencyKey: "partial"}, now); err != nil {
		t.Fatal(err)
	}
	check(20180, 29820)
	if _, err = s.payInvoiceAt(1, 1, PaymentInput{Amount: 18490, PaymentDate: "2026-01-05", IdempotencyKey: "remaining"}, now); err != nil {
		t.Fatal(err)
	}
	// Once paid, the next gym occurrence is reserved again.
	check(18680, 31320)
	if err = s.RevisePayment(1, 2, 0, "remove-remaining", now); err != nil {
		t.Fatal(err)
	}
	// Undoing the payment restores the pending charge and removes its reservation.
	check(20180, 29820)
}

func TestInvoiceClosesAfterCivilClosingDate(t *testing.T) {
	db := creditDB(t)
	s := NewService(db)
	now := time.Date(2026, 1, 5, 15, 0, 0, 0, time.UTC)
	if _, err := s.CreatePurchase(1, PurchaseInput{CardID: 1, Description: "Purchase", TotalAmount: 100, Installments: 1, PurchaseDate: "2026-01-05"}, now); err != nil {
		t.Fatal(err)
	}
	before, err := s.Invoice(1, 1, time.Date(2026, 1, 10, 15, 0, 0, 0, time.UTC))
	if err != nil || before.Status != "OPEN" {
		t.Fatalf("closing day %+v %v", before, err)
	}
	after, err := s.Invoice(1, 1, time.Date(2026, 1, 11, 15, 0, 0, 0, time.UTC))
	if err != nil || after.Status != "CLOSED" {
		t.Fatalf("after closing %+v %v", after, err)
	}
	var status string
	if err = db.QueryRow(`SELECT status FROM credit_invoices WHERE id=1`).Scan(&status); err != nil || status != "CLOSED" {
		t.Fatalf("stored status %s %v", status, err)
	}
}

func TestPaymentFailureRollsBackLedger(t *testing.T) {
	db := creditDB(t)
	s := NewService(db)
	now := time.Date(2026, 1, 5, 15, 0, 0, 0, time.UTC)
	if _, err := s.CreatePurchase(1, PurchaseInput{CardID: 1, Description: "Purchase", TotalAmount: 100, Installments: 1, PurchaseDate: "2026-01-05"}, now); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TRIGGER fail_payment BEFORE INSERT ON credit_invoice_payments BEGIN SELECT RAISE(ABORT,'test'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PayInvoice(1, 1, PaymentInput{Amount: 100, PaymentDate: "2026-01-05", IdempotencyKey: "key"}); err == nil {
		t.Fatal("payment should fail")
	}
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM transactions WHERE financial_role='INVOICE_PAYMENT'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("ledger count %d: %v", n, err)
	}
	v, err := s.Invoice(1, 1, now)
	if err != nil || v.Paid != 0 || v.Status != "OPEN" {
		t.Fatalf("invoice %+v %v", v, err)
	}
}

func TestDatabaseOwnershipConstraints(t *testing.T) {
	db := creditDB(t)
	if _, err := db.Exec(`INSERT INTO credit_invoices(user_id,card_id,closing_date,due_date) VALUES (2,1,'2026-01-10','2026-01-17')`); err == nil {
		t.Fatal("cross-user invoice accepted")
	}
	if _, err := db.Exec(`INSERT INTO recurring_expenses(user_id,name,amount,frequency,start_date,status,card_id) VALUES (2,'invalid',100,'MONTHLY','2026-01-01','ACTIVE',1)`); err == nil {
		t.Fatal("cross-user recurrence accepted")
	}
	if _, err := db.Exec(`DELETE FROM credit_cards WHERE id=1`); err == nil {
		t.Fatal("card was deleted")
	}
}

func TestCardLimitEditRespectsPurchasesPaymentsAndReservations(t *testing.T) {
	db := creditDB(t)
	s := NewService(db)
	now := time.Now()
	date := CivilDate(now).Format("2006-01-02")
	if _, err := db.Exec(`INSERT INTO recurring_expenses(user_id,name,amount,frequency,start_date,status,card_id) VALUES(1,'Subscription',200,'MONTHLY',?,'ACTIVE',1)`, date); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreatePurchase(1, PurchaseInput{CardID: 1, Description: "Purchase", TotalAmount: 600, Installments: 1, PurchaseDate: date}, now); err != nil {
		t.Fatal(err)
	}
	input := CardInput{Name: "Card", CreditLimit: 800, ClosingDay: 10, DueDay: 17}
	if _, err := s.UpdateCard(1, 1, input); err != nil {
		t.Fatalf("limit equal to commitment: %v", err)
	}
	input.CreditLimit = 799
	if _, err := s.UpdateCard(1, 1, input); err != ErrCardLimitBelowCommitted {
		t.Fatalf("limit below commitment: %v", err)
	}
	var invoice int64
	if err := db.QueryRow(`SELECT id FROM credit_invoices`).Scan(&invoice); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PayInvoice(1, invoice, PaymentInput{Amount: 100, PaymentDate: date, IdempotencyKey: "test-limit"}); err != nil {
		t.Fatal(err)
	}
	input.CreditLimit = 700
	if _, err := s.UpdateCard(1, 1, input); err != nil {
		t.Fatalf("limit after partial payment: %v", err)
	}
	if _, err := s.UpdateCard(2, 1, input); err != ErrCardNotFound {
		t.Fatalf("cross-user update: %v", err)
	}
}

func TestChangeCycleDaysPreservesClosedAndUpdatesFutureInvoices(t *testing.T) {
	db := creditDB(t)
	s := NewService(db)
	now := time.Now()
	date := CivilDate(now)
	if _, err := s.CreatePurchase(1, PurchaseInput{CardID: 1, Description: "Parcelada", TotalAmount: 600, Installments: 2, PurchaseDate: date.Format("2006-01-02")}, now); err != nil {
		t.Fatal(err)
	}
	previous := time.Date(date.Year(), date.Month()-1, 1, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
	if _, err := db.Exec(`INSERT INTO credit_invoices(user_id,card_id,closing_date,due_date,status) VALUES(1,1,?,?,'CLOSED')`, previous, previous); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UpdateCard(1, 1, CardInput{Name: "card", CreditLimit: 1000, ClosingDay: 25, DueDay: 5}); err != nil {
		t.Fatal(err)
	}
	var oldStatus string
	if err := db.QueryRow(`SELECT status FROM credit_invoices WHERE closing_date=?`, previous).Scan(&oldStatus); err != nil || oldStatus != "CLOSED" {
		t.Fatalf("closed cycle: %q %v", oldStatus, err)
	}
	rows, err := db.Query(`SELECT closing_date,due_date FROM credit_invoices WHERE closing_date>=? ORDER BY closing_date`, date.Format("2006-01-02"))
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	count := 0
	for rows.Next() {
		var closing, due string
		if err = rows.Scan(&closing, &due); err != nil {
			t.Fatal(err)
		}
		parsed, err := time.Parse("2006-01-02", closing)
		if err != nil {
			t.Fatal(err)
		}
		if parsed.Day() != 25 {
			t.Fatalf("closing %s", closing)
		}
		expected := time.Date(parsed.Year(), parsed.Month()+1, 5, 0, 0, 0, 0, time.UTC).Format("2006-01-02")
		if due != expected {
			t.Fatalf("due=%s expected=%s", due, expected)
		}
		count++
	}
	if err = rows.Err(); err != nil {
		t.Fatal(err)
	}
	if count < 1 {
		t.Fatal("expected future invoice")
	}
}

func TestDeleteCardRemovesRelatedRecordsAndPreservesOtherUsers(t *testing.T) {
	db := creditDB(t)
	s := NewService(db)
	now := time.Date(2026, 1, 5, 15, 0, 0, 0, time.UTC)
	if _, err := db.Exec(`INSERT INTO credit_cards(id,user_id,name,credit_limit,closing_day,due_day) VALUES(2,2,'other',1000,10,17)`); err != nil {
		t.Fatal(err)
	}
	purchase, err := s.CreatePurchase(1, PurchaseInput{CardID: 1, Description: "Purchase", TotalAmount: 600, Installments: 2, PurchaseDate: "2026-01-05"}, now)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.UpdatePurchase(1, purchase, PurchaseInput{Description: "Edited", TotalAmount: 600, Installments: 2, PurchaseDate: "2026-01-05"}, now); err != nil {
		t.Fatal(err)
	}
	payment, err := s.payInvoiceAt(1, 1, PaymentInput{Amount: 100, PaymentDate: "2026-01-05", IdempotencyKey: "payment"}, now)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.RevisePayment(1, payment, 150, "revision", now); err != nil {
		t.Fatal(err)
	}
	if _, err = s.RefundPurchase(1, purchase, RefundInput{RefundDate: "2026-01-07", IdempotencyKey: "refund"}); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO recurring_expenses(id,user_id,name,amount,frequency,start_date,status,card_id) VALUES(1,1,'recurring',100,'MONTHLY','2026-01-01','ACTIVE',1); INSERT INTO recurring_expense_payments(recurring_expense_id,credit_purchase_id,occurrence_date) VALUES(1,?,'2026-01-01')`, purchase); err != nil {
		t.Fatal(err)
	}
	if err = s.DeleteCard(2, 1); err != ErrCardNotFound {
		t.Fatalf("cross user: %v", err)
	}
	if err = s.DeleteCard(1, 1); err != nil {
		t.Fatal(err)
	}
	for _, table := range []string{"credit_cards", "credit_purchases", "credit_invoices", "credit_installments", "credit_invoice_payments", "credit_payment_adjustments", "credit_payment_purchase_locks", "credit_refunds", "credit_refund_allocations", "recurring_expenses", "recurring_expense_payments", "transactions", "credit_card_deletion_context", "credit_card_deletion_transactions"} {
		var count int
		query := "SELECT count(*) FROM " + table
		if table == "credit_cards" {
			query += " WHERE user_id=1"
		}
		if err = db.QueryRow(query).Scan(&count); err != nil || count != 0 {
			t.Fatalf("%s: count=%d err=%v", table, count, err)
		}
	}
	if _, err = s.GetCard(2, 2); err != nil {
		t.Fatalf("other card: %v", err)
	}
	if _, err = db.Exec(`DELETE FROM credit_cards WHERE id=2`); err == nil {
		t.Fatal("unprotected card deletion")
	}
}

func TestPurchaseInClosedCycleMovesToNextOpenCycle(t *testing.T) {
	db := creditDB(t)
	s := NewService(db)
	now := time.Date(2026, 1, 12, 15, 0, 0, 0, time.UTC)
	if _, err := db.Exec(`INSERT INTO credit_invoices(user_id,card_id,closing_date,due_date,status) VALUES(1,1,'2026-02-10','2026-02-17','CLOSED')`); err != nil {
		t.Fatal(err)
	}
	id, err := s.CreatePurchase(1, PurchaseInput{CardID: 1, Description: "Late", TotalAmount: 200, Installments: 2, PurchaseDate: "2026-01-01"}, now)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := db.Query(`SELECT i.closing_date FROM credit_installments x JOIN credit_invoices i ON i.id=x.invoice_id WHERE x.purchase_id=? ORDER BY x.installment_number`, id)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	dates := []string{}
	for rows.Next() {
		var d string
		if err = rows.Scan(&d); err != nil {
			t.Fatal(err)
		}
		dates = append(dates, d)
	}
	if len(dates) != 2 || dates[0] != "2026-03-10" || dates[1] != "2026-04-10" {
		t.Fatalf("dates %v", dates)
	}
	var date string
	if err = db.QueryRow(`SELECT purchase_date FROM credit_purchases WHERE id=?`, id).Scan(&date); err != nil || date != "2026-01-01" {
		t.Fatalf("purchase date %s %v", date, err)
	}
}
