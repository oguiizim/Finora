package recurring

import (
	"errors"
	"github.com/gin-gonic/gin"
	"github.com/oguiizim/finora/auth"
	"github.com/oguiizim/finora/credit"
	"net/http"
	"strconv"
	"time"
)

type Handler struct{ service *Service }

func InitHandler(s *Service) *Handler { return &Handler{s} }
func id(c *gin.Context) (int64, bool) {
	v, e := strconv.ParseInt(c.Param("id"), 10, 64)
	if e != nil || v < 1 {
		c.JSON(400, gin.H{"error": "invalid recurring expense id"})
		return 0, false
	}
	return v, true
}
func (h *Handler) Create(c *gin.Context) {
	var r UpsertExpense
	if e := c.ShouldBindJSON(&r); e != nil {
		c.JSON(400, gin.H{"error": e.Error()})
		return
	}
	if r.CategoryID == nil || *r.CategoryID < 1 {
		c.JSON(400, gin.H{"error": "category is required"})
		return
	}
	var categoryExists int
	if err := h.service.repository.db.QueryRow(`SELECT count(*) FROM categories WHERE id=? AND user_id=?`, *r.CategoryID, auth.UserID(c)).Scan(&categoryExists); err != nil || categoryExists != 1 {
		c.JSON(400, gin.H{"error": "invalid category"})
		return
	}
	v, e := h.service.Create(auth.UserID(c), r)
	if e != nil {
		if errors.Is(e, credit.ErrInsufficientLimit) {
			c.JSON(http.StatusConflict, gin.H{"error": "O cartão não possui limite disponível suficiente para registrar a cobrança."})
			return
		}
		c.JSON(400, gin.H{"error": e.Error()})
		return
	}
	c.JSON(201, gin.H{"recurring_expense": v})
}
func (h *Handler) List(c *gin.Context) {
	v, e := h.service.List(auth.UserID(c))
	if e != nil {
		c.JSON(500, gin.H{"error": e.Error()})
		return
	}
	c.JSON(200, gin.H{"recurring_expenses": v})
}
func (h *Handler) Update(c *gin.Context) {
	v, ok := id(c)
	if !ok {
		return
	}
	var r UpsertExpense
	if e := c.ShouldBindJSON(&r); e != nil {
		c.JSON(400, gin.H{"error": e.Error()})
		return
	}
	if r.CategoryID == nil || *r.CategoryID < 1 {
		c.JSON(400, gin.H{"error": "category is required"})
		return
	}
	var categoryExists int
	if err := h.service.repository.db.QueryRow(`SELECT count(*) FROM categories WHERE id=? AND user_id=?`, *r.CategoryID, auth.UserID(c)).Scan(&categoryExists); err != nil || categoryExists != 1 {
		c.JSON(400, gin.H{"error": "invalid category"})
		return
	}
	item, e := h.service.Update(auth.UserID(c), v, r)
	if e != nil {
		if errors.Is(e, credit.ErrInsufficientLimit) {
			c.JSON(http.StatusConflict, gin.H{"error": "O cartão não possui limite disponível suficiente para registrar a cobrança."})
			return
		}
		status := 400
		if e.Error() == "recurring expense not found" {
			status = 404
		}
		c.JSON(status, gin.H{"error": e.Error()})
		return
	}
	c.JSON(200, gin.H{"recurring_expense": item})
}
func (h *Handler) Delete(c *gin.Context) {
	v, ok := id(c)
	if !ok {
		return
	}
	if e := h.service.Delete(auth.UserID(c), v); e != nil {
		if e.Error() == "recurring expense not found" {
			c.JSON(404, gin.H{"error": "Gasto recorrente não encontrado."})
			return
		}
		c.JSON(500, gin.H{"error": "Não foi possível excluir o gasto recorrente. Tente novamente."})
		return
	}
	c.Status(204)
}
func (h *Handler) Projection(c *gin.Context) {
	months, _ := strconv.Atoi(c.DefaultQuery("months", "12"))
	p, e := h.service.Projection(auth.UserID(c), months, time.Now())
	if e != nil {
		c.JSON(500, gin.H{"error": e.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"projection": p})
}

func (h *Handler) Simulate(c *gin.Context) {
	var req UpsertExpense
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	months, _ := strconv.Atoi(c.DefaultQuery("months", "12"))
	p, err := h.service.Simulate(auth.UserID(c), months, time.Now(), req)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"projection": p})
}

func (h *Handler) Pending(c *gin.Context) {
	items, err := h.service.Pending(auth.UserID(c), businessNow())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "NÃ£o foi possÃ­vel carregar os gastos pendentes"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"occurrences": items})
}

func (h *Handler) Pay(c *gin.Context) {
	expenseID, ok := id(c)
	if !ok {
		return
	}
	var request struct {
		OccurrenceDate string `json:"occurrence_date"`
		CategoryID     *int64 `json:"category_id"`
	}
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Dados invÃ¡lidos"})
		return
	}
	err := h.service.Pay(auth.UserID(c), expenseID, request.OccurrenceDate, request.CategoryID, businessNow())
	if err != nil {
		if errors.Is(err, credit.ErrInsufficientLimit) || errors.Is(err, credit.ErrClosedInvoice) {
			c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
			return
		}
		switch err.Error() {
		case "recurring expense not found":
			c.JSON(http.StatusNotFound, gin.H{"error": "Gasto recorrente nÃ£o encontrado"})
		case "occurrence already accounted for":
			c.JSON(http.StatusConflict, gin.H{"error": "Esta ocorrÃªncia jÃ¡ foi contabilizada"})
		case "a valid category is required":
			c.JSON(http.StatusBadRequest, gin.H{"error": "Selecione uma categoria vÃ¡lida"})
		case "recurring expense is inactive", "invalid occurrence for recurring expense", "invalid occurrence date", "occurrence must be in the current month", "all installments paid":
			c.JSON(http.StatusBadRequest, gin.H{"error": "Esta ocorrÃªncia nÃ£o pode ser contabilizada"})
		default:
			c.JSON(http.StatusInternalServerError, gin.H{"error": "NÃ£o foi possÃ­vel contabilizar o gasto. Tente novamente."})
		}
		return
	}
	c.JSON(http.StatusCreated, gin.H{"success": true})
}

// CardBillingErrors returns unresolved automatic card charges for this user.
func (h *Handler) CardBillingErrors(c *gin.Context) {
	rows, err := h.service.repository.db.Query(`SELECT e.id,e.name,b.occurrence_date,b.message FROM recurring_card_billing_errors b JOIN recurring_expenses e ON e.id=b.recurring_expense_id WHERE e.user_id=? AND e.status='ACTIVE' AND e.card_id IS NOT NULL AND NOT EXISTS (SELECT 1 FROM recurring_expense_payments p WHERE p.recurring_expense_id=e.id AND p.occurrence_date=b.occurrence_date) ORDER BY b.occurrence_date`, auth.UserID(c))
	if err != nil {
		c.JSON(500, gin.H{"error": "Não foi possível carregar os avisos de cobrança."})
		return
	}
	defer rows.Close()
	type item struct {
		ID      int64  `json:"id"`
		Name    string `json:"name"`
		Date    string `json:"date"`
		Message string `json:"message"`
	}
	items := []item{}
	for rows.Next() {
		var v item
		if err = rows.Scan(&v.ID, &v.Name, &v.Date, &v.Message); err != nil {
			c.JSON(500, gin.H{"error": "Não foi possível carregar os avisos de cobrança."})
			return
		}
		items = append(items, v)
	}
	if err = rows.Err(); err != nil {
		c.JSON(500, gin.H{"error": "Não foi possível carregar os avisos de cobrança."})
		return
	}
	c.JSON(200, gin.H{"errors": items})
}

func (h *Handler) ProcessMyCardExpenses(c *gin.Context) {
	if err := h.service.ProcessDueCardExpensesForUser(auth.UserID(c), time.Now()); err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "Não foi possível verificar as cobranças de cartão."})
		return
	}
	c.Status(http.StatusNoContent)
}
