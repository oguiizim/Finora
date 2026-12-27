package database

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
	_ "github.com/tursodatabase/libsql-client-go/libsql"
	_ "modernc.org/sqlite"
	_ "turso.tech/database/tursogo"
)

type Migration struct {
	Id        int64
	Name      string
	Updated   bool
	CratedAt  time.Time
	UpdatedAt time.Time
}

// New opens the configured database. USE_CLOUD=false uses local SQLite; when it
// is true, NODE=development selects DEV_* credentials and any other NODE value
// selects PROD_* credentials.
func New() (*sql.DB, string, error) {
	if err := godotenv.Load(); err != nil && !os.IsNotExist(err) {
		return nil, "", err
	}
	dsn, driver, err := GetDatabaseConfig()
	if err != nil {
		return nil, "", err
	}
	db, err := sql.Open(driver, dsn)
	if err != nil {
		return nil, dsn, err
	}
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, dsn, err
	}
	return db, dsn, nil
}

func GetDatabaseConfig() (dsn, driver string, err error) {
	if os.Getenv("USE_CLOUD") != "true" {
		return GetDatabaseConfigFor("local")
	}
	if os.Getenv("NODE") == "development" {
		return GetDatabaseConfigFor("dev")
	}
	return GetDatabaseConfigFor("prod")
}

// GetDatabaseConfigFor selects a target without changing the server environment.
func GetDatabaseConfigFor(target string) (dsn, driver string, err error) {
	if target == "local" {
		name := os.Getenv("DATABASE_NAME")
		if name == "" {
			name = "local.db"
		}
		separator := "?"
		if strings.Contains(name, "?") {
			separator = "&"
		}
		return "file:" + name + separator + "_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)", "sqlite", nil
	}
	prefix := ""
	switch target {
	case "dev":
		prefix = "DEV"
	case "prod":
		prefix = "PROD"
	default:
		return "", "", errors.New("invalid database target")
	}
	urlKey, tokenKey := prefix+"_DATABASE_URL", prefix+"_DATABASE_AUTH_TOKEN"
	url, token := os.Getenv(urlKey), os.Getenv(tokenKey)
	if url == "" || token == "" {
		return "", "", errors.New(urlKey + " and " + tokenKey + " are required")
	}
	return url + "?authToken=" + token, "libsql", nil
}

// OpenTarget opens an explicitly selected database.
func OpenTarget(target string) (*sql.DB, error) {
	dsn, driver, err := GetDatabaseConfigFor(target)
	if err != nil {
		return nil, err
	}
	db, err := sql.Open(driver, dsn)
	if err != nil {
		return nil, err
	}
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

// Kept as compatibility helpers for callers that need an explicit target.
func NewCloudConnection() (*sql.DB, error) { db, _, err := New(); return db, err }
func NewLocalConnection() (*sql.DB, error) {
	db, err := sql.Open("sqlite", "file:local.db?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)")
	if err != nil {
		return nil, err
	}
	return db, nil
}

func SeedDatabase(db *sql.DB) {
	if err := EnsureMigrationsTable(db); err != nil {
		log.Fatal(err)
	}
}

func EnsureMigrationsTable(db *sql.DB) error {
	_, err := db.Exec(`CREATE TABLE IF NOT EXISTS migrations(
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		name TEXT NOT NULL UNIQUE,
		updated BOOLEAN DEFAULT (false),
		created_at TEXT NOT NULL DEFAULT (datetime('now')),
		updated_at TEXT DEFAULT (datetime('now'))
	)`)
	return err
}

// ExecMigrations applies each pending file and its history entry atomically.
func ExecMigrations(db *sql.DB, name string) error {
	if err := EnsureMigrationsTable(db); err != nil {
		return fmt.Errorf("create migrations table: %w", err)
	}
	dir := os.Getenv("DIRECTORY")
	if dir == "" {
		dir = "_sql"
	}
	files, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("read migrations directory: %w", err)
	}
	// Migration names start with a numeric sequence; lexicographic order would
	// apply 10 before 2 on a newly created database.
	sort.SliceStable(files, func(i, j int) bool {
		sequence := func(name string) (int64, bool) {
			prefix, _, ok := strings.Cut(name, "_")
			n, err := strconv.ParseInt(prefix, 10, 64)
			return n, ok && err == nil && n >= 0
		}
		a, aok := sequence(files[i].Name())
		b, bok := sequence(files[j].Name())
		if aok != bok {
			return aok
		}
		if aok && a != b {
			return a < b
		}
		return files[i].Name() < files[j].Name()
	})
	for _, file := range files {
		if file.IsDir() || filepath.Ext(file.Name()) != ".sql" {
			continue
		}
		var updated bool
		err := db.QueryRow(`SELECT updated FROM migrations WHERE name = ?`, file.Name()).Scan(&updated)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("check migration %s: %w", file.Name(), err)
		}
		if err == nil && updated {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, file.Name()))
		if err != nil {
			return fmt.Errorf("read migration %s: %w", file.Name(), err)
		}
		tx, err := db.Begin()
		if err != nil {
			return fmt.Errorf("begin migration %s: %w", file.Name(), err)
		}
		if _, err = tx.Exec(string(data)); err == nil {
			_, err = tx.Exec(`INSERT INTO migrations(name, updated) VALUES (?, true) ON CONFLICT(name) DO UPDATE SET updated=true, updated_at=datetime('now')`, file.Name())
		}
		if err != nil {
			tx.Rollback()
			return fmt.Errorf("apply migration %s: %w", file.Name(), err)
		}
		if err = tx.Commit(); err != nil {
			return fmt.Errorf("commit migration %s: %w", file.Name(), err)
		}
		log.Printf("Migration: %s | Database: %s", file.Name(), name)
	}
	return nil
}
