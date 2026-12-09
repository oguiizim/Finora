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
	if err != nil || dsn != "file:test.db" || driver != "sqlite" {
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
	for _, tc := range []struct{ target, dsn, driver string }{{"local", "file:custom.db", "sqlite"}, {"dev", "libsql://dev?authToken=dev-token", "libsql"}, {"prod", "libsql://prod?authToken=prod-token", "libsql"}} {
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
