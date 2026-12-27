package handler

import (
	"crypto/subtle"
	"net/http"
	"os"
	"time"

	"github.com/oguiizim/finora/database"
	"github.com/oguiizim/finora/recurring"
)

// Handler is a synchronous Vercel cron entrypoint; no background goroutine is
// relied on after the serverless invocation returns.
func Handler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	secret := os.Getenv("CRON_SECRET")
	if secret == "" || subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+secret)) != 1 {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if os.Getenv("VERCEL") == "1" && os.Getenv("USE_CLOUD") != "true" {
		http.Error(w, "Serviço indisponível", http.StatusServiceUnavailable)
		return
	}
	db, _, err := database.New()
	if err != nil {
		http.Error(w, "Serviço indisponível", http.StatusServiceUnavailable)
		return
	}
	defer db.Close()
	if err = recurring.InitService(recurring.InitRepository(db)).ProcessDueCardExpenses(time.Now()); err != nil {
		http.Error(w, "Serviço indisponível", http.StatusServiceUnavailable)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
