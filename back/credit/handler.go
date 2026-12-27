package credit

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/oguiizim/finora/auth"
)

type Handler struct{ service *Service }

func NewHandler(service *Service) *Handler { return &Handler{service: service} }

func cardID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id < 1 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid card id"})
		return 0, false
	}
	return id, true
}
func cardError(c *gin.Context, err error) {
	status := http.StatusInternalServerError
	message := "unable to process card"
	if errors.Is(err, ErrCardNotFound) {
		status = http.StatusNotFound
		message = err.Error()
	} else if errors.Is(err, ErrCardConflict) || errors.Is(err, ErrCardLimitBelowCommitted) {
		status = http.StatusConflict
		message = err.Error()
	} else if errors.Is(err, ErrInvalidCard) {
		status = http.StatusBadRequest
		message = err.Error()
	}
	c.JSON(status, gin.H{"error": message})
}

func (h *Handler) Activate(c *gin.Context) {
	id, ok := cardID(c)
	if !ok {
		return
	}
	if err := h.service.ActivateCard(auth.UserID(c), id); err != nil {
		cardError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
func (h *Handler) Create(c *gin.Context) {
	var input CardInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(400, gin.H{"error": "invalid request"})
		return
	}
	card, err := h.service.CreateCard(auth.UserID(c), input)
	if err != nil {
		cardError(c, err)
		return
	}
	c.JSON(201, gin.H{"card": card})
}
func (h *Handler) List(c *gin.Context) {
	cards, err := h.service.ListCards(auth.UserID(c))
	if err != nil {
		c.JSON(500, gin.H{"error": "unable to list cards"})
		return
	}
	c.JSON(200, gin.H{"cards": cards})
}
func (h *Handler) Get(c *gin.Context) {
	id, ok := cardID(c)
	if !ok {
		return
	}
	card, err := h.service.GetCard(auth.UserID(c), id)
	if err != nil {
		cardError(c, err)
		return
	}
	c.JSON(200, gin.H{"card": card})
}
func (h *Handler) Update(c *gin.Context) {
	id, ok := cardID(c)
	if !ok {
		return
	}
	var input CardInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(400, gin.H{"error": "invalid request"})
		return
	}
	card, err := h.service.UpdateCard(auth.UserID(c), id, input)
	if err != nil {
		cardError(c, err)
		return
	}
	c.JSON(200, gin.H{"card": card})
}
func (h *Handler) Deactivate(c *gin.Context) {
	id, ok := cardID(c)
	if !ok {
		return
	}
	if err := h.service.DeactivateCard(auth.UserID(c), id); err != nil {
		cardError(c, err)
		return
	}
	c.Status(204)
}
