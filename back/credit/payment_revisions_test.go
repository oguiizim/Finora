package credit

import (
	"testing"
	"time"

	"github.com/oguiizim/finora/transaction"
)

func TestAdvancePaymentAllowsLaterPurchasesButLocksEarlier(t *testing.T) {
	db := creditDB(t)
	s := NewService(db)
	now := time.Date(2026, 1, 5, 15, 0, 0, 0, time.UTC)
	old := PurchaseInput{CardID: 1, Description: "Old", TotalAmount: 200, Installments: 1, PurchaseDate: "2026-01-05"}
	oldID, err := s.CreatePurchase(1, old, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.payInvoiceAt(1, 1, PaymentInput{Amount: 200, PaymentDate: "2026-01-05", IdempotencyKey: "first"}, now); err != nil {
		t.Fatal(err)
	}
	invoice, err := s.Invoice(1, 1, now)
	if err != nil || invoice.Status != "OPEN" || invoice.Balance != 0 {
		t.Fatalf("invoice %+v %v", invoice, err)
	}
	old.TotalAmount = 250
	if err = s.UpdatePurchase(1, oldID, old, now); err != ErrPurchaseConflict {
		t.Fatalf("old purchase: %v", err)
	}
	newPurchase := PurchaseInput{CardID: 1, Description: "New", TotalAmount: 300, Installments: 1, PurchaseDate: "2026-01-07"}
	newID, err := s.CreatePurchase(1, newPurchase, now)
	if err != nil {
		t.Fatal(err)
	}
	newPurchase.TotalAmount = 400
	if err = s.UpdatePurchase(1, newID, newPurchase, now); err != nil {
		t.Fatalf("new purchase: %v", err)
	}
	invoice, err = s.Invoice(1, 1, now)
	if err != nil || invoice.Status != "OPEN" || invoice.Total != 600 || invoice.Balance != 400 {
		t.Fatalf("invoice %+v %v", invoice, err)
	}
}

func TestPaymentRevisionAndDeletionReconcileHistory(t *testing.T) {
	db := creditDB(t)
	s := NewService(db)
	now := time.Date(2026, 1, 5, 15, 0, 0, 0, time.UTC)
	purchase := PurchaseInput{CardID: 1, Description: "Purchase", TotalAmount: 600, Installments: 1, PurchaseDate: "2026-01-05"}
	id, err := s.CreatePurchase(1, purchase, now)
	if err != nil {
		t.Fatal(err)
	}
	payment, err := s.payInvoiceAt(1, 1, PaymentInput{Amount: 200, PaymentDate: "2026-01-05", IdempotencyKey: "pay"}, now)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.RevisePayment(2, payment, 100, "wrong-user", now); err != ErrPaymentNotFound {
		t.Fatalf("cross user: %v", err)
	}
	if err = s.RevisePayment(1, payment, 300, "update", now); err != nil {
		t.Fatal(err)
	}
	if err = s.RevisePayment(1, payment, 300, "update", now); err != nil {
		t.Fatalf("idempotency: %v", err)
	}
	if err = s.RevisePayment(1, payment, 700, "too-much", now); err != ErrPaymentConflict {
		t.Fatalf("overpay: %v", err)
	}
	invoice, err := s.Invoice(1, 1, now)
	if err != nil || invoice.Paid != 300 || invoice.Balance != 300 {
		t.Fatalf("invoice %+v %v", invoice, err)
	}
	if err = s.RevisePayment(1, payment, 0, "delete", now); err != nil {
		t.Fatal(err)
	}
	invoice, err = s.Invoice(1, 1, now)
	if err != nil || invoice.Paid != 0 || invoice.Balance != 600 {
		t.Fatalf("invoice %+v %v", invoice, err)
	}
	list, err := s.Payments(1, 1)
	if err != nil || len(list) != 0 {
		t.Fatalf("payments %+v %v", list, err)
	}
	summary, err := transaction.InitRepository(db).Summary(1)
	if err != nil || summary.Balance != 0 || summary.Expense != 0 {
		t.Fatalf("summary %+v %v", summary, err)
	}
	purchase.TotalAmount = 500
	if err = s.UpdatePurchase(1, id, purchase, now); err != nil {
		t.Fatalf("purchase remains locked after deletion: %v", err)
	}
}

func TestFuturePaymentIsRejectedAndInactiveCardCanSettle(t *testing.T) {
	db := creditDB(t)
	s := NewService(db)
	now := time.Date(2026, 1, 5, 15, 0, 0, 0, time.UTC)
	if _, err := s.CreatePurchase(1, PurchaseInput{CardID: 1, Description: "Compra", TotalAmount: 100, Installments: 1, PurchaseDate: "2026-01-05"}, now); err != nil {
		t.Fatal(err)
	}
	if _, err := s.payInvoiceAt(1, 1, PaymentInput{Amount: 100, PaymentDate: "2026-01-06", IdempotencyKey: "future"}, now); err != ErrFuturePayment {
		t.Fatalf("future: %v", err)
	}
	id, err := s.payInvoiceAt(1, 1, PaymentInput{Amount: 100, PaymentDate: "2026-01-05", IdempotencyKey: "paid"}, now)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.DeactivateCard(1, 1); err != nil {
		t.Fatal(err)
	}
	if err = s.RevisePayment(1, id, 50, "correct", now); err != nil {
		t.Fatal(err)
	}
	if _, err = s.payInvoiceAt(1, 1, PaymentInput{Amount: 50, PaymentDate: "2026-01-05", IdempotencyKey: "settle"}, now); err != nil {
		t.Fatal(err)
	}
}

func TestUnchangedPaymentRevisionConsumesIdempotencyKey(t *testing.T) {
	db := creditDB(t)
	s := NewService(db)
	now := time.Date(2026, 1, 5, 15, 0, 0, 0, time.UTC)
	if _, err := s.CreatePurchase(1, PurchaseInput{CardID: 1, Description: "Compra", TotalAmount: 200, Installments: 1, PurchaseDate: "2026-01-05"}, now); err != nil {
		t.Fatal(err)
	}
	id, err := s.payInvoiceAt(1, 1, PaymentInput{Amount: 100, PaymentDate: "2026-01-05", IdempotencyKey: "paid"}, now)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.RevisePayment(1, id, 100, "no-change", now); err != nil {
		t.Fatal(err)
	}
	if err = s.RevisePayment(1, id, 100, "no-change", now); err != nil {
		t.Fatal(err)
	}
	if err = s.RevisePayment(1, id, 90, "no-change", now); err != ErrPaymentConflict {
		t.Fatalf("reused key: %v", err)
	}
	if err = s.DeleteCard(1, 1); err != nil {
		t.Fatalf("delete card with no-op key: %v", err)
	}
}

func TestEarlyPaidLegacyInvoiceAcceptsNewPurchase(t *testing.T) {
	db := creditDB(t)
	s := NewService(db)
	now := time.Date(2026, 12, 7, 15, 0, 0, 0, time.UTC)
	if _, err := db.Exec(`UPDATE credit_cards SET closing_day=12,due_day=20 WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	input := PurchaseInput{CardID: 1, Description: "Inicial", TotalAmount: 100, Installments: 1, PurchaseDate: "2026-12-07"}
	if _, err := s.CreatePurchase(1, input, now); err != nil {
		t.Fatal(err)
	}
	if _, err := s.payInvoiceAt(1, 1, PaymentInput{Amount: 100, PaymentDate: "2026-12-07", IdempotencyKey: "pay"}, now); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE credit_invoices SET status='PAID' WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	input.Description = "Nova"
	if _, err := s.CreatePurchase(1, input, now); err != nil {
		t.Fatal(err)
	}
	invoice, err := s.Invoice(1, 1, now)
	if err != nil || invoice.Status != "OPEN" || invoice.Balance != 100 {
		t.Fatalf("invoice %+v %v", invoice, err)
	}
	var count int
	if err = db.QueryRow(`SELECT count(*) FROM credit_invoices`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("cycles %d %v", count, err)
	}
}

func TestPaidPurchaseAllowsMetadataButNotValueChanges(t *testing.T) {
	db := creditDB(t)
	s := NewService(db)
	now := time.Date(2026, 1, 5, 15, 0, 0, 0, time.UTC)
	if _, err := db.Exec(`INSERT INTO categories(id,user_id,name) VALUES(20,1,'Nova')`); err != nil {
		t.Fatal(err)
	}
	input := PurchaseInput{CardID: 1, Description: "Original", TotalAmount: 100, Installments: 1, PurchaseDate: "2026-01-05"}
	id, err := s.CreatePurchase(1, input, now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.payInvoiceAt(1, 1, PaymentInput{Amount: 50, PaymentDate: "2026-01-05", IdempotencyKey: "pay"}, now); err != nil {
		t.Fatal(err)
	}
	category := int64(20)
	input.Description = "Corrigido"
	input.CategoryID = &category
	if err = s.UpdatePurchase(1, id, input, now); err != nil {
		t.Fatal(err)
	}
	p, err := s.Purchase(1, id)
	if err != nil || p.Description != "Corrigido" || p.CategoryID == nil || *p.CategoryID != 20 {
		t.Fatalf("purchase %+v %v", p, err)
	}
	input.TotalAmount = 120
	if err = s.UpdatePurchase(1, id, input, now); err != ErrPurchaseConflict {
		t.Fatalf("changed paid amount: %v", err)
	}
}
