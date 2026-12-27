package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCronRejectsUnauthenticatedRequestsAndLocalDatabaseOnVercel(t *testing.T) {
	t.Setenv("CRON_SECRET", "test-secret")
	t.Setenv("VERCEL", "1")
	t.Setenv("USE_CLOUD", "false")
	for _, tc := range []struct {
		auth string
		want int
	}{{"", http.StatusUnauthorized}, {"test-secret", http.StatusUnauthorized}, {"Bearer wrong", http.StatusUnauthorized}, {"Bearer test-secret", http.StatusServiceUnavailable}} {
		r := httptest.NewRequest(http.MethodGet, "/api/cron/recurring-cards", nil)
		r.Header.Set("Authorization", tc.auth)
		w := httptest.NewRecorder()
		Handler(w, r)
		if w.Code != tc.want {
			t.Fatalf("auth %q: got %d want %d", tc.auth, w.Code, tc.want)
		}
	}
}

func TestCronRejectsMissingSecretAndNonGetMethods(t *testing.T) {
	t.Setenv("CRON_SECRET", "")
	w := httptest.NewRecorder()
	Handler(w, httptest.NewRequest(http.MethodGet, "/api/cron/recurring-cards", nil))
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("missing secret: %d", w.Code)
	}
	t.Setenv("CRON_SECRET", "test-secret")
	w = httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodPost, "/api/cron/recurring-cards", nil)
	r.Header.Set("Authorization", "Bearer test-secret")
	Handler(w, r)
	if w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST: %d", w.Code)
	}
}
