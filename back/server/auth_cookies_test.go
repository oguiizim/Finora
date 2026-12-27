package server

import (
	"bytes"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/oguiizim/finora/auth"
	"github.com/oguiizim/finora/database"
)

func TestCookieSessionRefreshExpirationAndLogout(t *testing.T) {
	gin.SetMode(gin.TestMode)
	t.Setenv("DIRECTORY", filepath.Join("..", "_sql"))
	t.Setenv("COOKIE_SECURE", "")
	t.Setenv("COOKIE_SAMESITE", "")
	db, err := sql.Open("sqlite", "file::memory:?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err = database.ExecMigrations(db, "test"); err != nil {
		t.Fatal(err)
	}
	manager, err := auth.NewTokenManager("01234567890123456789012345678901")
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	router.Use(corsMiddleware())
	registerRoutes(router.Group("/api"), db, manager)
	request := func(method, path, body string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path, bytes.NewBufferString(body))
		r.Header.Set("Content-Type", "application/json")
		for _, c := range cookies {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		return w
	}
	registered := request("POST", "/api/auth/register", `{"name":"teste","password":"12345678"}`)
	if registered.Code != 201 {
		t.Fatalf("register %d %s", registered.Code, registered.Body.String())
	}
	var body map[string]any
	if err = json.Unmarshal(registered.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if _, ok := body["access_token"]; ok {
		t.Fatal("access token in JSON")
	}
	if _, ok := body["refresh_token"]; ok {
		t.Fatal("refresh token in JSON")
	}
	var access, refresh *http.Cookie
	for _, c := range registered.Result().Cookies() {
		if !c.HttpOnly || c.SameSite != http.SameSiteLaxMode {
			t.Fatalf("unsafe cookie %+v", c)
		}
		switch c.Name {
		case "finora_access":
			access = c
		case "finora_refresh":
			refresh = c
		}
	}
	if access == nil || refresh == nil || access.MaxAge != 900 || refresh.MaxAge < 86398 || refresh.MaxAge > 86400 || refresh.Path != "/api/auth" {
		t.Fatalf("cookies access=%+v refresh=%+v", access, refresh)
	}
	var expires int64
	if err = db.QueryRow(`SELECT refresh_expires_at FROM users WHERE id=1`).Scan(&expires); err != nil || expires < time.Now().Add(23*time.Hour+59*time.Minute).Unix() || expires > time.Now().Add(24*time.Hour+time.Minute).Unix() {
		t.Fatalf("refresh expiry %d %v", expires, err)
	}
	if w := request("GET", "/api/auth/me", "", access); w.Code != 200 {
		t.Fatalf("me %d %s", w.Code, w.Body.String())
	}
	deadline := time.Now().Add(time.Minute).Unix()
	if _, err = db.Exec(`UPDATE users SET refresh_expires_at=? WHERE id=1`, deadline); err != nil {
		t.Fatal(err)
	}
	t.Setenv("COOKIE_SAMESITE", "none")
	rotated := request("POST", "/api/auth/refresh", "", refresh)
	if rotated.Code != 200 {
		t.Fatalf("refresh %d %s", rotated.Code, rotated.Body.String())
	}
	if w := request("POST", "/api/auth/refresh", "", refresh); w.Code != 401 {
		t.Fatalf("replay %d", w.Code)
	}
	for _, c := range rotated.Result().Cookies() {
		if !c.Secure || c.SameSite != http.SameSiteNoneMode {
			t.Fatalf("cross-site cookie %+v", c)
		}
		if c.MaxAge < 1 || c.MaxAge > 60 {
			t.Fatalf("cookie outlives fixed session deadline: %+v", c)
		}
		if c.Name == "finora_refresh" {
			refresh = c
		}
		if c.Name == "finora_access" {
			access = c
		}
	}
	if err = db.QueryRow(`SELECT refresh_expires_at FROM users WHERE id=1`).Scan(&expires); err != nil || expires != deadline {
		t.Fatalf("refresh extended session: %d want %d: %v", expires, deadline, err)
	}
	parts := strings.Split(access.Value, ".")
	if len(parts) != 3 {
		t.Fatal("invalid access token")
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatal(err)
	}
	var claims auth.Claims
	if err = json.Unmarshal(payload, &claims); err != nil || claims.Expires > deadline {
		t.Fatalf("access outlives session: %+v %v", claims, err)
	}
	if _, err = db.Exec(`UPDATE users SET refresh_expires_at=? WHERE id=1`, time.Now().Add(-time.Second).Unix()); err != nil {
		t.Fatal(err)
	}
	if w := request("POST", "/api/auth/refresh", "", refresh); w.Code != 401 {
		t.Fatalf("expired refresh %d", w.Code)
	}
	if w := request("POST", "/api/auth/logout", "", access, refresh); w.Code != 204 {
		t.Fatalf("logout %d %s", w.Code, w.Body.String())
	} else {
		for _, c := range w.Result().Cookies() {
			if c.MaxAge >= 0 {
				t.Fatalf("cookie not cleared %+v", c)
			}
		}
	}
	r := httptest.NewRequest("POST", "/api/auth/refresh", nil)
	r.Header.Set("Origin", "https://evil.example")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatalf("cross-origin post %d", w.Code)
	}
	r = httptest.NewRequest("POST", "/api/auth/refresh", nil)
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, r)
	if w.Code != 403 { t.Fatalf("browser request without origin %d", w.Code) }
}
