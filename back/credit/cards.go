package credit

import (
	"database/sql"
	"errors"
	"strings"
	"time"
)

type Card struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	CreditLimit int64  `json:"credit_limit"`
	ClosingDay  int    `json:"closing_day"`
	DueDay      int    `json:"due_day"`
	IsActive    bool   `json:"is_active"`
	CreatedAt   string `json:"created_at"`
	UpdatedAt   string `json:"updated_at"`
}

type CardInput struct {
	Name        string `json:"name"`
	CreditLimit int64  `json:"credit_limit"`
	ClosingDay  int    `json:"closing_day"`
	DueDay      int    `json:"due_day"`
}

type Service struct{ db *sql.DB }

var ErrCardNotFound = errors.New("card not found")
var ErrCardConflict = errors.New("card has existing obligations or billing cycles")
var ErrInvalidCard = errors.New("invalid card name, limit, closing day or due day")
var ErrCardLimitBelowCommitted = errors.New("credit limit below committed amount")

func NewService(db *sql.DB) *Service { return &Service{db: db} }

func validateCard(c CardInput) error {
	if strings.TrimSpace(c.Name) == "" || c.CreditLimit <= 0 || c.ClosingDay < 1 || c.ClosingDay > 31 || c.DueDay < 1 || c.DueDay > 31 {
		return ErrInvalidCard
	}
	return nil
}

func scanCard(row interface{ Scan(...any) error }) (*Card, error) {
	var c Card
	err := row.Scan(&c.ID, &c.Name, &c.CreditLimit, &c.ClosingDay, &c.DueDay, &c.IsActive, &c.CreatedAt, &c.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrCardNotFound
	}
	return &c, err
}

// Lock the card while checking commitments so simultaneous purchases or
// recurring charges cannot invalidate the new limit.
func (s *Service) UpdateCard(user, id int64, input CardInput) (*Card, error) {
	if err := validateCard(input); err != nil {
		return nil, err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	if err = LockCard(tx, user, id); err != nil {
		return nil, err
	}
	limit, err := LimitInTransaction(tx, user, id, time.Now())
	if err != nil {
		return nil, err
	}
	if input.CreditLimit < limit.Committed {
		return nil, ErrCardLimitBelowCommitted
	}
	var oldClosing, oldDue int
	if err = tx.QueryRow(`SELECT closing_day,due_day FROM credit_cards WHERE id=? AND user_id=?`, id, user).Scan(&oldClosing, &oldDue); err != nil {
		return nil, err
	}
	if oldClosing != input.ClosingDay || oldDue != input.DueDay {
		if err = updateOpenCycles(tx, user, id, input.ClosingDay, input.DueDay, time.Now()); err != nil {
			return nil, err
		}
	}
	result, err := tx.Exec(`UPDATE credit_cards SET name=?, credit_limit=?, closing_day=?, due_day=?, updated_at=datetime('now')
		WHERE id=? AND user_id=? AND is_active=1`,
		strings.TrimSpace(input.Name), input.CreditLimit, input.ClosingDay, input.DueDay, id, user)
	if err != nil {
		return nil, err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return nil, err
	}
	if n == 0 {
		return nil, ErrCardConflict
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetCard(user, id)
}

// Existing closed cycles retain their dates. Open and future cycles keep their
// month and installments while adopting the new closing and due days.
func updateOpenCycles(tx *sql.Tx, user, card int64, closingDay, dueDay int, now time.Time) error {
	today := CivilDate(now).Format("2006-01-02")
	rows, err := tx.Query(`SELECT id,closing_date FROM credit_invoices WHERE user_id=? AND card_id=? AND closing_date>=? ORDER BY closing_date`, user, card, today)
	if err != nil {
		return err
	}
	type cycle struct {
		id   int64
		date string
	}
	cycles := []cycle{}
	for rows.Next() {
		var c cycle
		if err = rows.Scan(&c.id, &c.date); err != nil {
			rows.Close()
			return err
		}
		cycles = append(cycles, c)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, c := range cycles {
		old, err := time.Parse("2006-01-02", c.date)
		if err != nil {
			return err
		}
		start := time.Date(old.Year(), old.Month(), 1, 0, 0, 0, 0, time.UTC)
		closing, due, err := Cycle(start, closingDay, dueDay, 0)
		if err != nil {
			return err
		}
		date := closing.Format("2006-01-02")
		if seen[date] {
			return ErrCardConflict
		}
		seen[date] = true
		var conflicting int
		if err = tx.QueryRow(`SELECT count(*) FROM credit_invoices WHERE card_id=? AND user_id=? AND id!=? AND closing_date=?`, card, user, c.id, date).Scan(&conflicting); err != nil {
			return err
		}
		if conflicting > 0 {
			return ErrCardConflict
		}
		if _, err = tx.Exec(`UPDATE credit_invoices SET closing_date=?,due_date=?,updated_at=datetime('now') WHERE id=? AND user_id=?`, date, due.Format("2006-01-02"), c.id, user); err != nil {
			return err
		}
		if err = syncInvoiceTx(tx, user, c.id, now); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) ActivateCard(user, id int64) error {
	result, err := s.db.Exec(`UPDATE credit_cards SET is_active=1,updated_at=datetime('now') WHERE id=? AND user_id=? AND is_active=0`, id, user)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		if _, err := s.GetCard(user, id); err != nil {
			return err
		}
		return ErrCardConflict
	}
	return nil
}

func (s *Service) DeactivateCard(user, id int64) error {
	result, err := s.db.Exec(`UPDATE credit_cards SET is_active=0, updated_at=datetime('now')
		WHERE id=? AND user_id=? AND is_active=1
		AND NOT EXISTS (SELECT 1 FROM credit_installments WHERE card_id=credit_cards.id AND status='PENDING')
		AND NOT EXISTS (SELECT 1 FROM recurring_expenses WHERE card_id=credit_cards.id AND status='ACTIVE')`, id, user)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		if _, err := s.GetCard(user, id); err != nil {
			return err
		}
		return ErrCardConflict
	}
	return nil
}

const cardColumns = `id,name,credit_limit,closing_day,due_day,is_active,created_at,updated_at`

func (s *Service) GetCard(user, id int64) (*Card, error) {
	return scanCard(s.db.QueryRow(`SELECT `+cardColumns+` FROM credit_cards WHERE user_id=? AND id=?`, user, id))
}

func (s *Service) ListCards(user int64) ([]Card, error) {
	rows, err := s.db.Query(`SELECT `+cardColumns+` FROM credit_cards WHERE user_id=? ORDER BY id DESC`, user)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cards := []Card{}
	for rows.Next() {
		c, err := scanCard(rows)
		if err != nil {
			return nil, err
		}
		cards = append(cards, *c)
	}
	return cards, rows.Err()
}

func (s *Service) CreateCard(user int64, input CardInput) (*Card, error) {
	if err := validateCard(input); err != nil {
		return nil, err
	}
	r, err := s.db.Exec(`INSERT INTO credit_cards(user_id,name,credit_limit,closing_day,due_day) VALUES(?,?,?,?,?)`, user, strings.TrimSpace(input.Name), input.CreditLimit, input.ClosingDay, input.DueDay)
	if err != nil {
		return nil, err
	}
	id, err := r.LastInsertId()
	if err != nil {
		return nil, err
	}
	return s.GetCard(user, id)
}
