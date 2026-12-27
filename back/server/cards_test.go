package server

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/oguiizim/finora/auth"
	"github.com/oguiizim/finora/credit"
	"github.com/oguiizim/finora/database"
)

func TestCardRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	t.Setenv("DIRECTORY", filepath.Join("..", "_sql"))
	db, err := sql.Open("sqlite", "file::memory:?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err = database.ExecMigrations(db, "test"); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO users(id,nome,senha) VALUES (1,'one','x'),(2,'two','x')`); err != nil {
		t.Fatal(err)
	}
	tokens, err := auth.NewTokenManager("01234567890123456789012345678901")
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	registerRoutes(router.Group("/api"), db, tokens)
	token1, _ := tokens.NewAccessToken(1)
	token2, _ := tokens.NewAccessToken(2)
	request := func(method, path, token, body string, expected int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		if w.Code != expected {
			t.Fatalf("%s %s: status %d want %d: %s", method, path, w.Code, expected, w.Body.String())
		}
		return w
	}
	body := `{"name":"Principal","credit_limit":100000,"closing_day":10,"due_day":17}`
	request("GET", "/api/card/all", "", "", http.StatusUnauthorized)
	request("POST", "/api/card/", token1, `{"name":"x","credit_limit":1,"closing_day":32,"due_day":1}`, 400)
	w := request("POST", "/api/card/", token1, body, 201)
	var response struct {
		Card struct {
			ID int64 `json:"id"`
		} `json:"card"`
	}
	if err = json.Unmarshal(w.Body.Bytes(), &response); err != nil || response.Card.ID != 1 {
		t.Fatalf("response %s: %v", w.Body.String(), err)
	}
	request("GET", "/api/card/1", token2, "", 404)
	request("PUT", "/api/card/1", token2, body, 404)
	request("DELETE", "/api/card/1", token2, "", 404)
	request("GET", "/api/card/all", token1, "", 200)
	request("PUT", "/api/card/1", token1, `{"name":"Alterado","credit_limit":200000,"closing_day":11,"due_day":18}`, 200)
	if _, err = db.Exec(`INSERT INTO recurring_expenses(user_id,name,amount,frequency,start_date,status,card_id) VALUES (1,'Teste',100,'MONTHLY','2026-01-01','ACTIVE',1)`); err != nil {
		t.Fatal(err)
	}
	request("DELETE", "/api/card/1", token1, "", 409)
	request("PUT", "/api/card/1", token1, `{"name":"Alterado","credit_limit":99,"closing_day":11,"due_day":18}`, 409)
	if _, err = db.Exec(`UPDATE recurring_expenses SET status='INACTIVE'`); err != nil {
		t.Fatal(err)
	}
	request("DELETE", "/api/card/1", token1, "", 204)
	w = request("GET", "/api/card/1", token1, "", 200)
	if !bytes.Contains(w.Body.Bytes(), []byte(`"is_active":false`)) {
		t.Fatal(w.Body.String())
	}
	request("POST", "/api/card/1/activate", token2, "", 404)
	request("POST", "/api/card/1/activate", token1, "", 204)
	w = request("GET", "/api/card/1", token1, "", 200)
	if !bytes.Contains(w.Body.Bytes(), []byte(`"is_active":true`)) {
		t.Fatal(w.Body.String())
	}
}

func TestCreditRoutesAndUserIsolation(t *testing.T) {
	gin.SetMode(gin.TestMode)
	t.Setenv("DIRECTORY", filepath.Join("..", "_sql"))
	db, err := sql.Open("sqlite", "file::memory:?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if err = database.ExecMigrations(db, "test"); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO users(id,nome,senha) VALUES (1,'one','x'),(2,'two','x'); INSERT INTO categories(id,user_id,name) VALUES (1,1,'Teste'); INSERT INTO credit_cards(id,user_id,name,credit_limit,closing_day,due_day) VALUES (1,1,'card',1000,31,5)`); err != nil {
		t.Fatal(err)
	}
	tokens, _ := auth.NewTokenManager("01234567890123456789012345678901")
	one, _ := tokens.NewAccessToken(1)
	two, _ := tokens.NewAccessToken(2)
	router := gin.New()
	registerRoutes(router.Group("/api"), db, tokens)
	req := func(method, path, token, body string, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path, bytes.NewBufferString(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s: got %d want %d: %s", method, path, w.Code, want, w.Body.String())
		}
		return w
	}
	body := `{"description":"Teste","total_amount":600,"installments":2,"category_id":1,"purchase_date":"` + credit.CivilDate(time.Now()).Format("2006-01-02") + `"}`
	req("POST", "/api/card/1/purchases", one, `{"description":"Sem categoria","total_amount":100,"installments":1,"purchase_date":"2026-01-01"}`, 400)
	req("POST", "/api/card/1/purchases", two, body, 404)
	req("POST", "/api/card/1/purchases", one, body, 201)
	req("GET", "/api/card/1/purchases", one, "", 200)
	req("GET", "/api/credit-purchase/1", two, "", 404)
	req("GET", "/api/card/1/invoices", one, "", 200)
	req("GET", "/api/credit-invoice/1", two, "", 404)
	req("POST", "/api/credit-invoice/1/payments", two, `{"amount":50,"payment_date":"2026-01-01","idempotency_key":"key"}`, 404)
	req("POST", "/api/credit-invoice/1/payments", one, `{"amount":50,"payment_date":"2026-01-01","idempotency_key":"key"}`, 201)
	w := req("GET", "/api/card/1/payments", one, "", 200)
	if !bytes.Contains(w.Body.Bytes(), []byte(`"amount":50`)) {
		t.Fatalf("history: %s", w.Body.String())
	}
	req("GET", "/api/card/1/payments", two, "", 404)
	req("PUT", "/api/credit-payment/1", one, `{"amount":75,"idempotency_key":"edit-key"}`, 204)
	w = req("GET", "/api/card/1/payments", one, "", 200)
	if !bytes.Contains(w.Body.Bytes(), []byte(`"amount":75`)) {
		t.Fatalf("updated history: %s", w.Body.String())
	}
	if _, err = db.Exec(`UPDATE credit_invoices SET status='PAID' WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	req("POST", "/api/credit-invoice/1/reopen", two, "", 404)
	req("POST", "/api/credit-invoice/1/reopen", one, "", 204)
	var status string
	if err = db.QueryRow(`SELECT status FROM credit_invoices WHERE id=1`).Scan(&status); err != nil || status != "OPEN" {
		t.Fatalf("reopened invoice status %q: %v", status, err)
	}
	req("PUT", "/api/credit-purchase/1", one, body, 200)
	changedAmount := `{"description":"Teste","total_amount":700,"installments":2,"category_id":1,"purchase_date":"` + credit.CivilDate(time.Now()).Format("2006-01-02") + `"}`
	req("PUT", "/api/credit-purchase/1", one, changedAmount, 409)
	req("GET", "/api/card/1/limit", one, "", 200)
	if _, err = db.Exec(`INSERT INTO recurring_expenses(id,user_id,name,amount,category_id,frequency,start_date,status,card_id) VALUES(9,1,'Aviso',100,1,'MONTHLY','2026-01-01','ACTIVE',1); INSERT INTO recurring_card_billing_errors(recurring_expense_id,occurrence_date,message) VALUES(9,'2026-01-01','Limite insuficiente')`); err != nil {
		t.Fatal(err)
	}
	w = req("GET", "/api/recurring-expense/card-errors", one, "", 200)
	if !bytes.Contains(w.Body.Bytes(), []byte("Limite insuficiente")) {
		t.Fatalf("missing warning: %s", w.Body.String())
	}
	w = req("GET", "/api/recurring-expense/card-errors", two, "", 200)
	if bytes.Contains(w.Body.Bytes(), []byte("Limite insuficiente")) {
		t.Fatalf("warning leaked: %s", w.Body.String())
	}
	if _, err = db.Exec(`UPDATE credit_invoices SET closing_date='2000-01-01',status='CLOSED' WHERE id=1`); err != nil {
		t.Fatal(err)
	}
	req("POST", "/api/credit-invoice/1/reopen", one, "", 409)
	req("DELETE", "/api/card/1/permanent", two, "", 404)
	req("DELETE", "/api/card/1/permanent", one, "", 204)
	req("GET", "/api/card/1", one, "", 404)
}
