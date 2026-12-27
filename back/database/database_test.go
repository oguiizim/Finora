package database

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
)

func TestGetDatabaseConfig(t *testing.T) {
	t.Setenv("USE_CLOUD", "false")
	t.Setenv("DATABASE_NAME", "test.db")
	dsn, driver, err := GetDatabaseConfig()
	if err != nil || dsn != "file:test.db?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)" || driver != "sqlite" {
		t.Fatalf("local config = %q, %q, %v", dsn, driver, err)
	}
}

func TestGetDatabaseConfigCloudEnvironments(t *testing.T) {
	for _, test := range []struct{ node, prefix string }{{"development", "DEV"}, {"production", "PROD"}} {
		t.Run(test.node, func(t *testing.T) {
			t.Setenv("USE_CLOUD", "true")
			t.Setenv("NODE", test.node)
			t.Setenv("DEV_DATABASE_URL", "libsql://dev")
			t.Setenv("DEV_DATABASE_AUTH_TOKEN", "dev-token")
			t.Setenv("PROD_DATABASE_URL", "libsql://prod")
			t.Setenv("PROD_DATABASE_AUTH_TOKEN", "prod-token")
			dsn, driver, err := GetDatabaseConfig()
			if err != nil || driver != "libsql" || dsn == "" {
				t.Fatalf("cloud config = %q, %q, %v", dsn, driver, err)
			}
		})
	}
}

func TestExplicitDatabaseTargets(t *testing.T) {
	t.Setenv("DATABASE_NAME", "custom.db")
	t.Setenv("DEV_DATABASE_URL", "libsql://dev")
	t.Setenv("DEV_DATABASE_AUTH_TOKEN", "dev-token")
	t.Setenv("PROD_DATABASE_URL", "libsql://prod")
	t.Setenv("PROD_DATABASE_AUTH_TOKEN", "prod-token")
	for _, tc := range []struct{ target, dsn, driver string }{{"local", "file:custom.db?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)", "sqlite"}, {"dev", "libsql://dev?authToken=dev-token", "libsql"}, {"prod", "libsql://prod?authToken=prod-token", "libsql"}} {
		dsn, driver, err := GetDatabaseConfigFor(tc.target)
		if err != nil || dsn != tc.dsn || driver != tc.driver {
			t.Fatalf("%s: %s %s %v", tc.target, dsn, driver, err)
		}
	}
	t.Setenv("DEV_DATABASE_AUTH_TOKEN", "")
	if _, _, err := GetDatabaseConfigFor("dev"); err == nil {
		t.Fatal("expected incomplete config error")
	}
	if _, _, err := GetDatabaseConfigFor("unknown"); err == nil {
		t.Fatal("expected invalid target error")
	}
}

func TestExecMigrationsTracksAndRollsBack(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("DIRECTORY", dir)
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("1_create.sql", `CREATE TABLE example (id INTEGER); INSERT INTO example VALUES (1);`)
	if err = ExecMigrations(db, "test"); err != nil {
		t.Fatal(err)
	}
	if err = ExecMigrations(db, "test"); err != nil {
		t.Fatal(err)
	}
	var count int
	if err = db.QueryRow(`SELECT count(*) FROM example`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("count %d: %v", count, err)
	}
	write("2_failure.sql", `CREATE TABLE partial (id INTEGER); INSERT INTO missing_table VALUES (1);`)
	if err = ExecMigrations(db, "test"); err == nil {
		t.Fatal("expected failure")
	}
	if err = db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE name='partial'`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("migration not rolled back: %d %v", count, err)
	}
	if err = db.QueryRow(`SELECT count(*) FROM migrations WHERE name='2_failure.sql'`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("failure recorded: %d %v", count, err)
	}
	write("2_failure.sql", `CREATE TABLE partial (id INTEGER);`)
	if err = ExecMigrations(db, "test"); err != nil {
		t.Fatal(err)
	}
}

func TestProjectMigrationsOnEmptyDatabase(t *testing.T) {
	t.Setenv("DIRECTORY", filepath.Join("..", "_sql"))
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err = ExecMigrations(db, "test"); err != nil {
		t.Fatal(err)
	}
	files, err := os.ReadDir(filepath.Join("..", "_sql"))
	if err != nil {
		t.Fatal(err)
	}
	want := 0
	for _, file := range files {
		if !file.IsDir() && filepath.Ext(file.Name()) == ".sql" {
			want++
		}
	}
	var n int
	if err = db.QueryRow(`SELECT count(*) FROM migrations WHERE updated=true`).Scan(&n); err != nil || n != want {
		t.Fatalf("migrations applied: %d, %v", n, err)
	}
	if err = ExecMigrations(db, "test"); err != nil {
		t.Fatal(err)
	}
}

func TestMigrationsUseNumericOrder(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("DIRECTORY", dir)
	for name, content := range map[string]string{
		"1_create.sql": `CREATE TABLE example (id INTEGER);`,
		"2_insert.sql": `INSERT INTO example VALUES (1);`,
		"10_alter.sql": `ALTER TABLE example ADD COLUMN value INTEGER;`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err := ExecMigrations(db, "test"); err != nil {
		t.Fatal(err)
	}
	var order string
	if err := db.QueryRow(`SELECT group_concat(name, ',') FROM (SELECT name FROM migrations ORDER BY id)`).Scan(&order); err != nil {
		t.Fatal(err)
	}
	if order != "1_create.sql,2_insert.sql,10_alter.sql" {
		t.Fatalf("unexpected order: %s", order)
	}
}

func TestCreditRollbacksOnEmptyDatabase(t *testing.T) {
	t.Setenv("DIRECTORY", filepath.Join("..", "_sql"))
	db, err := sql.Open("sqlite", "file::memory:?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err = ExecMigrations(db, "test"); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"19_credit_payment_noop_keys.sql", "17_recurring_card_automation.sql", "16_credit_card_deletion.sql", "15_credit_default_category.sql", "14_payment_revisions.sql", "13_credit_integrity.sql", "12_credit_refunds.sql", "11_credit_ledger.sql", "10_credit_cards.sql"} {
		content, err := os.ReadFile(filepath.Join("..", "rollback", name))
		if err != nil {
			t.Fatal(err)
		}
		tx, err := db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		if _, err = tx.Exec(string(content)); err != nil {
			tx.Rollback()
			t.Fatalf("%s: %v", name, err)
		}
		if err = tx.Commit(); err != nil {
			t.Fatal(err)
		}
	}
	var n int
	if err = db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type='table' AND name='credit_cards'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("cards table count %d: %v", n, err)
	}
	if err = ExecMigrations(db, "test"); err != nil {
		t.Fatalf("reapplying after rollback: %v", err)
	}
}

func TestDefaultCreditCategoryMigrationReusesAndRollsBack(t *testing.T) {
	t.Setenv("DIRECTORY", filepath.Join("..", "_sql"))
	db, err := sql.Open("sqlite", "file::memory:?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err = ExecMigrations(db, "test"); err != nil {
		t.Fatal(err)
	}
	rollback, err := os.ReadFile(filepath.Join("..", "rollback", "15_credit_default_category.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(string(rollback)); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"one", "two", "three", "four"} {
		if _, err = db.Exec(`INSERT INTO users(nome,senha) VALUES(?, 'hash')`, name); err != nil {
			t.Fatal(err)
		}
	}
	for i, name := range []string{"Cartão", "Crédito", "Cartão de Crédito"} {
		if _, err = db.Exec(`INSERT INTO categories(user_id,name) VALUES(?,?)`, i+1, name); err != nil {
			t.Fatal(err)
		}
	}
	migration, err := os.ReadFile(filepath.Join("..", "_sql", "15_credit_default_category.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(string(migration)); err != nil {
		t.Fatal(err)
	}
	var count int
	if err = db.QueryRow(`SELECT count(*) FROM categories WHERE user_id IN (1,2,3,4)`).Scan(&count); err != nil || count != 4 {
		t.Fatalf("categories: %d %v", count, err)
	}
	if err = db.QueryRow(`SELECT count(*) FROM categories WHERE user_id=4 AND name='Cartão de Crédito'`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("created category: %d %v", count, err)
	}
	if _, err = db.Exec(string(rollback)); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow(`SELECT count(*) FROM categories`).Scan(&count); err != nil || count != 3 {
		t.Fatalf("rollback categories: %d %v", count, err)
	}
}
