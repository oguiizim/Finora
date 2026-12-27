package user

import (
	"errors"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/oguiizim/finora/auth"
)

type Handler struct{ service *Service }

func InitHandler(service *Service) *Handler { return &Handler{service: service} }
func (h *Handler) Register(c *gin.Context) {
	var req RegisterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request"})
		return
	}
	session, err := h.service.Register(req)
	h.respondSession(c, session, err, http.StatusCreated)
}
func (h *Handler) Login(c *gin.Context) {
	var req LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request"})
		return
	}
	session, err := h.service.Login(req)
	h.respondSession(c, session, err, http.StatusOK)
}
func (h *Handler) Refresh(c *gin.Context) {
	token, err := c.Cookie("finora_refresh")
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid credentials"})
		return
	}
	session, err := h.service.Refresh(token)
	h.respondSession(c, session, err, http.StatusOK)
}
func (h *Handler) Logout(c *gin.Context) {
	if err := h.service.Logout(auth.UserID(c)); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not logout"})
		return
	}
	setAuthCookies(c, "", "", 0, -1)
	c.Status(http.StatusNoContent)
}
func (h *Handler) Me(c *gin.Context) {
	u, err := h.service.Me(auth.UserID(c))
	if errors.Is(err, ErrNotFound) {
		c.JSON(http.StatusNotFound, gin.H{"error": "user not found"})
		return
	}
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "could not load user"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"user": u})
}
func (h *Handler) respondSession(c *gin.Context, session *Session, err error, success int) {
	if errors.Is(err, ErrInvalidCredentials) {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid credentials"})
		return
	}
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	setAuthCookies(c, session.AccessToken, session.RefreshToken, session.RefreshExpiresAt, 1)
	c.JSON(success, gin.H{"user": session.User})
}

func setAuthCookies(c *gin.Context, access, refresh string, refreshExpiry int64, direction int) {
	secure := c.Request.TLS != nil || strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "https") || os.Getenv("COOKIE_SECURE") == "true"
	sameSite := http.SameSiteLaxMode
	if strings.EqualFold(os.Getenv("COOKIE_SAMESITE"), "none") {
		sameSite = http.SameSiteNoneMode
		secure = true
	}
	makeCookie := func(name, value, path string, age int) {
		maxAge := age * direction
		expires := time.Now().Add(time.Duration(maxAge) * time.Second)
		if direction < 0 {
			maxAge = -1
			expires = time.Unix(1, 0)
		}
		http.SetCookie(c.Writer, &http.Cookie{Name: name, Value: value, Path: path, MaxAge: maxAge, Expires: expires, HttpOnly: true, Secure: secure, SameSite: sameSite})
	}
	remaining := int(refreshExpiry - time.Now().Unix())
	if direction > 0 && remaining < 1 {
		remaining = 1
	}
	accessAge := int(auth.AccessTokenLifetime.Seconds())
	if direction > 0 && remaining < accessAge {
		accessAge = remaining
	}
	makeCookie("finora_access", access, "/api", accessAge)
	makeCookie("finora_refresh", refresh, "/api/auth", remaining)
}
