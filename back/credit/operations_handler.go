package credit

import (
	"errors"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/oguiizim/finora/auth"
)

func operationError(c *gin.Context, err error) {
	status := http.StatusInternalServerError
	message := "unable to process credit operation"
	switch {
	case errors.Is(err, ErrCardNotFound), errors.Is(err, ErrInvoiceNotFound), errors.Is(err, ErrPurchaseNotFound), errors.Is(err, ErrPaymentNotFound):
		status = http.StatusNotFound
		message = err.Error()
	case errors.Is(err, ErrCardConflict), errors.Is(err, ErrPurchaseConflict), errors.Is(err, ErrPaymentConflict), errors.Is(err, ErrClosedInvoice), errors.Is(err, ErrInsufficientLimit), errors.Is(err, ErrPaymentHasRefund):
		status = http.StatusConflict
		message = err.Error()
	case errors.Is(err, ErrFuturePayment), err.Error() == "description is required", err.Error() == "invalid amount or installment count", err.Error() == "invalid purchase date", err.Error() == "category not found":
		status = http.StatusBadRequest
		message = err.Error()
	}
	c.JSON(status, gin.H{"error": message})
}

func (h *Handler) RevisePayment(c *gin.Context) {
	id, ok := cardID(c)
	if !ok {
		return
	}
	var input struct {
		Amount         int64  `json:"amount"`
		IdempotencyKey string `json:"idempotency_key"`
	}
	if err := c.ShouldBindJSON(&input); err != nil || input.Amount <= 0 {
		c.JSON(400, gin.H{"error": "invalid payment amount"})
		return
	}
	if input.IdempotencyKey == "" {
		input.IdempotencyKey = c.GetHeader("Idempotency-Key")
	}
	if err := h.service.RevisePayment(auth.UserID(c), id, input.Amount, input.IdempotencyKey, time.Now()); err != nil {
		operationError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
func (h *Handler) DeletePayment(c *gin.Context) {
	id, ok := cardID(c)
	if !ok {
		return
	}
	key := c.GetHeader("Idempotency-Key")
	if err := h.service.RevisePayment(auth.UserID(c), id, 0, key, time.Now()); err != nil {
		operationError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h *Handler) Limit(c *gin.Context) {
	id, ok := cardID(c)
	if !ok {
		return
	}
	v, err := h.service.Limit(auth.UserID(c), id, time.Now())
	if err != nil {
		operationError(c, err)
		return
	}
	c.JSON(200, gin.H{"limit": v})
}
func (h *Handler) CreatePurchase(c *gin.Context) {
	id, ok := cardID(c)
	if !ok {
		return
	}
	var input PurchaseInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(400, gin.H{"error": "invalid request"})
		return
	}
	if input.CategoryID == nil || *input.CategoryID < 1 {
		c.JSON(400, gin.H{"error": "category is required"})
		return
	}
	input.CardID = id
	user := auth.UserID(c)
	purchaseID, err := h.service.CreatePurchase(user, input, time.Now())
	if err != nil {
		operationError(c, err)
		return
	}
	p, err := h.service.Purchase(user, purchaseID)
	if err != nil {
		operationError(c, err)
		return
	}
	c.JSON(201, gin.H{"purchase": p})
}
func (h *Handler) Purchases(c *gin.Context) {
	id, ok := cardID(c)
	if !ok {
		return
	}
	v, err := h.service.Purchases(auth.UserID(c), id)
	if err != nil {
		operationError(c, err)
		return
	}
	c.JSON(200, gin.H{"purchases": v})
}
func (h *Handler) Purchase(c *gin.Context) {
	id, ok := cardID(c)
	if !ok {
		return
	}
	v, err := h.service.Purchase(auth.UserID(c), id)
	if err != nil {
		operationError(c, err)
		return
	}
	c.JSON(200, gin.H{"purchase": v})
}
func (h *Handler) CancelPurchase(c *gin.Context) {
	id, ok := cardID(c)
	if !ok {
		return
	}
	if err := h.service.CancelPurchase(auth.UserID(c), id, time.Now()); err != nil {
		operationError(c, err)
		return
	}
	c.Status(204)
}
func (h *Handler) UpdatePurchase(c *gin.Context) {
	id, ok := cardID(c)
	if !ok {
		return
	}
	var input PurchaseInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(400, gin.H{"error": "invalid request"})
		return
	}
	user := auth.UserID(c)
	if input.CategoryID == nil || *input.CategoryID < 1 {
		c.JSON(400, gin.H{"error": "category is required"})
		return
	}
	if err := h.service.UpdatePurchase(user, id, input, time.Now()); err != nil {
		operationError(c, err)
		return
	}
	p, err := h.service.Purchase(user, id)
	if err != nil {
		operationError(c, err)
		return
	}
	c.JSON(200, gin.H{"purchase": p})
}
func (h *Handler) RefundPurchase(c *gin.Context) {
	id, ok := cardID(c)
	if !ok {
		return
	}
	var input RefundInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(400, gin.H{"error": "invalid request"})
		return
	}
	if input.IdempotencyKey == "" {
		input.IdempotencyKey = c.GetHeader("Idempotency-Key")
	}
	refundID, err := h.service.RefundPurchase(auth.UserID(c), id, input)
	if err != nil {
		operationError(c, err)
		return
	}
	c.JSON(201, gin.H{"refund_id": refundID})
}
func (h *Handler) Invoices(c *gin.Context) {
	id, ok := cardID(c)
	if !ok {
		return
	}
	now := time.Now()
	v, err := h.service.Invoices(auth.UserID(c), id, now)
	if err != nil {
		operationError(c, err)
		return
	}
	filter := c.Query("filter")
	card, err := h.service.GetCard(auth.UserID(c), id)
	if err != nil {
		operationError(c, err)
		return
	}
	closing, _, err := Cycle(CivilDate(now), card.ClosingDay, card.DueDay, 0)
	if err != nil {
		operationError(c, err)
		return
	}
	currentClosing := closing.Format("2006-01-02")
	items := []Invoice{}
	for _, i := range v {
		if filter == "" || filter == "all" || (filter == "open" && i.Status == "OPEN") || (filter == "closed" && i.Status == "CLOSED") || (filter == "paid" && i.Status == "PAID") || (filter == "future" && i.ClosingDate > currentClosing && i.Status == "OPEN") || (filter == "history" && i.Status != "OPEN") {
			items = append(items, i)
		}
	}
	if filter != "" && filter != "all" && filter != "open" && filter != "closed" && filter != "paid" && filter != "future" && filter != "history" {
		c.JSON(400, gin.H{"error": "invalid invoice filter"})
		return
	}
	c.JSON(200, gin.H{"invoices": items})
}

func (h *Handler) CurrentInvoice(c *gin.Context) {
	id, ok := cardID(c)
	if !ok {
		return
	}
	now := time.Now()
	card, err := h.service.GetCard(auth.UserID(c), id)
	if err != nil {
		operationError(c, err)
		return
	}
	closing, _, err := Cycle(CivilDate(now), card.ClosingDay, card.DueDay, 0)
	if err != nil {
		operationError(c, err)
		return
	}
	items, err := h.service.Invoices(auth.UserID(c), id, now)
	if err != nil {
		operationError(c, err)
		return
	}
	for _, v := range items {
		if v.ClosingDate == closing.Format("2006-01-02") {
			c.JSON(200, gin.H{"invoice": v})
			return
		}
	}
	operationError(c, ErrInvoiceNotFound)
}
func (h *Handler) Invoice(c *gin.Context) {
	id, ok := cardID(c)
	if !ok {
		return
	}
	v, err := h.service.Invoice(auth.UserID(c), id, time.Now())
	if err != nil {
		operationError(c, err)
		return
	}
	c.JSON(200, gin.H{"invoice": v})
}
func (h *Handler) ReopenInvoice(c *gin.Context) {
	id, ok := cardID(c)
	if !ok {
		return
	}
	if err := h.service.ReopenInvoice(auth.UserID(c), id, time.Now()); err != nil {
		operationError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
func (h *Handler) Installments(c *gin.Context) {
	id, ok := cardID(c)
	if !ok {
		return
	}
	v, err := h.service.Installments(auth.UserID(c), id)
	if err != nil {
		operationError(c, err)
		return
	}
	c.JSON(200, gin.H{"installments": v})
}
func (h *Handler) Payments(c *gin.Context) {
	id, ok := cardID(c)
	if !ok {
		return
	}
	v, err := h.service.Payments(auth.UserID(c), id)
	if err != nil {
		operationError(c, err)
		return
	}
	c.JSON(200, gin.H{"payments": v})
}

func (h *Handler) CardPayments(c *gin.Context) {
	id, ok := cardID(c)
	if !ok {
		return
	}
	items, err := h.service.CardPayments(auth.UserID(c), id)
	if err != nil {
		operationError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"payments": items})
}
func (h *Handler) PayInvoice(c *gin.Context) {
	id, ok := cardID(c)
	if !ok {
		return
	}
	var input PaymentInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(400, gin.H{"error": "invalid request"})
		return
	}
	if input.IdempotencyKey == "" {
		input.IdempotencyKey = c.GetHeader("Idempotency-Key")
	}
	user := auth.UserID(c)
	paymentID, err := h.service.PayInvoice(user, id, input)
	if err != nil {
		operationError(c, err)
		return
	}
	c.JSON(201, gin.H{"payment_id": paymentID})
}

func (h *Handler) DeleteCard(c *gin.Context) {
	id, ok := cardID(c)
	if !ok {
		return
	}
	if err := h.service.DeleteCard(auth.UserID(c), id); err != nil {
		operationError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
