package server

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/oguiizim/finora/auth"
	"github.com/oguiizim/finora/database"
)

func TestMainRouterServesAPIAndCron(t *testing.T) {
	gin.SetMode(gin.TestMode)
	t.Setenv("DIRECTORY", filepath.Join("..", "_sql"))
	t.Setenv("CRON_SECRET", "test-cron-secret")
	t.Setenv("FRONTEND_ORIGINS", "https://front.example.com")
	db, err := sql.Open("sqlite", "file::memory:?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err = database.ExecMigrations(db, "test"); err != nil {
		t.Fatal(err)
	}
	tokens, err := auth.NewTokenManager("01234567890123456789012345678901")
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	router.Use(corsMiddleware())
	registerRoutes(router.Group("/api"), db, tokens)
	for _, tc := range []struct {
		method, path, authorization string
		want                        int
	}{
		{http.MethodGet, "/api/health", "", http.StatusOK},
		{http.MethodGet, "/api/card/all", "", http.StatusUnauthorized},
		{http.MethodGet, "/api/cron/recurring-cards", "", http.StatusUnauthorized},
		{http.MethodGet, "/api/cron/recurring-cards", "Bearer test-cron-secret", http.StatusNoContent},
		{http.MethodOptions, "/api/card/all", "", http.StatusNoContent},
	} {
		r := httptest.NewRequest(tc.method, tc.path, nil)
		r.Header.Set("Authorization", tc.authorization)
		r.Header.Set("Origin", "https://front.example.com")
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != tc.want || w.Header().Get("Access-Control-Allow-Origin") != "https://front.example.com" {
			t.Errorf("%s %s: status %d, origin %q; want %d", tc.method, tc.path, w.Code, w.Header().Get("Access-Control-Allow-Origin"), tc.want)
		}
		if tc.method != http.MethodOptions && w.Header().Get("Cache-Control") != "private, no-store" {
			t.Errorf("%s %s: response should not be cached: %q", tc.method, tc.path, w.Header().Get("Cache-Control"))
		}
	}
}

func TestVercelRejectsLocalDatabase(t *testing.T) {
	t.Setenv("VERCEL", "1")
	t.Setenv("USE_CLOUD", "false")
	if db, err := connectDatabase(); err == nil {
		db.Close()
		t.Fatal("Vercel accepted a local SQLite database")
	}
}
