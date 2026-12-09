package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/joho/godotenv"
	"github.com/oguiizim/finora/database"
)

func main() {
	all := flag.Bool("all", false, "run migrations on local, development and production databases")
	flag.Parse()
	if flag.NArg() != 0 {
		log.Fatal("unexpected arguments; use -all to migrate all configured databases")
	}
	if err := godotenv.Load(); err != nil && !os.IsNotExist(err) {
		log.Fatal(err)
	}
	if !*all {
		db, _, err := database.New()
		if err != nil {
			log.Fatalf("database connection failed: %s", safeError(err))
		}
		defer db.Close()
		if err := database.ExecMigrations(db, "server"); err != nil {
			log.Fatalf("migration failed: %s", safeError(err))
		}
		log.Print("Server database migrations completed")
		return
	}
	failures := 0
	for _, target := range []string{"local", "dev", "prod"} {
		if target != "local" {
			prefix := strings.ToUpper(target)
			if os.Getenv(prefix+"_DATABASE_URL") == "" && os.Getenv(prefix+"_DATABASE_AUTH_TOKEN") == "" {
				log.Printf("Skipping %s: not configured", target)
				continue
			}
		}
		if err := migrateTarget(target); err != nil {
			failures++
			log.Printf("Migration failed for %s: %s", target, safeError(err))
			continue
		}
		log.Printf("Migrations completed for %s", target)
	}
	if failures > 0 {
		log.Fatalf("%d database(s) failed", failures)
	}
}

func migrateTarget(target string) error {
	db, err := database.OpenTarget(target)
	if err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	defer db.Close()
	return database.ExecMigrations(db, target)
}

func safeError(err error) string {
	message := err.Error()
	for _, key := range []string{"DEV_DATABASE_URL", "DEV_DATABASE_AUTH_TOKEN", "PROD_DATABASE_URL", "PROD_DATABASE_AUTH_TOKEN"} {
		if secret := os.Getenv(key); secret != "" {
			message = strings.ReplaceAll(message, secret, "[redacted]")
		}
	}
	return message
}
