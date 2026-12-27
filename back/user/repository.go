package user

import (
	"database/sql"
	"errors"
)

var ErrNotFound = errors.New("user not found")

type Repository struct{ db *sql.DB }

func InitRepository(db *sql.DB) *Repository { return &Repository{db: db} }

func (r *Repository) Create(name, password string) (*User, error) {
	tx, err := r.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	result, err := tx.Exec(`INSERT INTO users (nome, senha, ativo) VALUES (?, ?, true)`, name, password)
	if err != nil {
		return nil, err
	}
	id, err := result.LastInsertId()
	if err != nil {
		return nil, err
	}
	if _, err = tx.Exec(`INSERT INTO categories(user_id,name) VALUES(?,'Cartão de Crédito')`, id); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return r.ByID(id)
}
func (r *Repository) ByName(name string) (*User, error) {
	var u User
	err := r.db.QueryRow(`SELECT id, nome, senha, ativo FROM users WHERE nome = ?`, name).Scan(&u.ID, &u.Name, &u.Password, &u.Active)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &u, err
}
func (r *Repository) ByID(id int64) (*User, error) {
	var u User
	err := r.db.QueryRow(`SELECT id, nome, senha, ativo FROM users WHERE id = ?`, id).Scan(&u.ID, &u.Name, &u.Password, &u.Active)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &u, err
}
func (r *Repository) ByRefreshToken(tokenHash string, now int64) (*User, int64, error) {
	var u User
	var expiry int64
	err := r.db.QueryRow(`SELECT id, nome, senha, ativo, refresh_expires_at FROM users WHERE refresh_token = ? AND refresh_expires_at > ?`, tokenHash, now).Scan(&u.ID, &u.Name, &u.Password, &u.Active, &expiry)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, 0, ErrNotFound
	}
	if err != nil {
		return nil, 0, err
	}
	return &u, expiry, nil
}
func (r *Repository) SaveRefreshToken(id int64, tokenHash string, expiresAt int64) error {
	_, err := r.db.Exec(`UPDATE users SET refresh_token=?, refresh_expires_at=? WHERE id=?`, tokenHash, expiresAt, id)
	return err
}
func (r *Repository) RotateRefreshToken(id int64, oldHash, newHash string, now int64) (bool, error) {
	result, err := r.db.Exec(`UPDATE users SET refresh_token=? WHERE id=? AND refresh_token=? AND refresh_expires_at>?`, newHash, id, oldHash, now)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	return n == 1, err
}
