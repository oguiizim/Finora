package credit

import (
	"database/sql"
	"testing"

	_ "modernc.org/sqlite"
)

func TestCreateAndListCardsAreScopedToOwner(t *testing.T) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	_, err = db.Exec(`CREATE TABLE credit_cards(id INTEGER PRIMARY KEY,user_id INTEGER NOT NULL,name TEXT NOT NULL,credit_limit INTEGER NOT NULL,closing_day INTEGER NOT NULL,due_day INTEGER NOT NULL,is_active INTEGER NOT NULL DEFAULT 1,created_at TEXT NOT NULL DEFAULT 'now',updated_at TEXT NOT NULL DEFAULT 'now')`)
	if err != nil {
		t.Fatal(err)
	}
	s := NewService(db)
	card, err := s.CreateCard(1, CardInput{Name: "Cartão", CreditLimit: 10000, ClosingDay: 10, DueDay: 17})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.GetCard(2, card.ID); err == nil {
		t.Fatal("another user accessed card")
	}
	cards, err := s.ListCards(2)
	if err != nil || len(cards) != 0 {
		t.Fatalf("cards=%v err=%v", cards, err)
	}
	if _, err = s.CreateCard(1, CardInput{Name: "invalid", CreditLimit: 100, ClosingDay: 32, DueDay: 1}); err == nil {
		t.Fatal("invalid closing day accepted")
	}
}
