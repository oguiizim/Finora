package server

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/joho/godotenv"
	"github.com/oguiizim/finora/auth"
	"github.com/oguiizim/finora/category"
	"github.com/oguiizim/finora/credit"
	"github.com/oguiizim/finora/database"
	"github.com/oguiizim/finora/recurring"
	"github.com/oguiizim/finora/transaction"
	"github.com/oguiizim/finora/user"
)

func NewHandler() (http.Handler, error) {
	if err := godotenv.Load(); err != nil && !os.IsNotExist(err) {
		return nil, err
	}

	db, err := connectDatabase()
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("database connection failed: %w", err)
	}

	router := gin.New()
	router.Use(gin.Logger(), gin.Recovery(), corsMiddleware())
	tokens, err := auth.NewTokenManager(os.Getenv("JWT_SECRET"))
	if err != nil {
		db.Close()
		return nil, err
	}
	registerRoutes(router.Group("/api"), db, tokens)
	if os.Getenv("VERCEL") != "1" {
		recurring.InitService(recurring.InitRepository(db)).StartCardExpenseScheduler()
	}
	return router, nil
}

func connectDatabase() (*sql.DB, error) {
	if os.Getenv("USE_CLOUD") == "true" {
		db, _, err := database.New()
		return db, err
	}
	if os.Getenv("VERCEL") == "1" {
		return nil, fmt.Errorf("USE_CLOUD=true is required on Vercel; local SQLite storage is ephemeral")
	}
	db, _, err := database.New()
	return db, err
}

func registerRoutes(api *gin.RouterGroup, db *sql.DB, tokens *auth.TokenManager) {
	// API responses contain user-specific data and must not be cached by a proxy.
	api.Use(func(c *gin.Context) {
		c.Header("Cache-Control", "private, no-store")
		c.Next()
	})
	categoryHandler := category.InitHandler(category.InitService(category.InitRepository(db)))
	transactionHandler := transaction.InitHandler(transaction.InitService(transaction.InitRepository(db)))
	recurringHandler := recurring.InitHandler(recurring.InitService(recurring.InitRepository(db)))
	userHandler := user.InitHandler(user.InitService(user.InitRepository(db), tokens))
	cardHandler := credit.NewHandler(credit.NewService(db))

	authRoutes := api.Group("/auth")
	authRoutes.Use(func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")
		c.Next()
	})
	authRoutes.POST("/register", userHandler.Register)
	authRoutes.POST("/login", userHandler.Login)
	authRoutes.POST("/refresh", userHandler.Refresh)
	authRoutes.GET("/me", auth.RequireAuthentication(tokens), userHandler.Me)
	authRoutes.POST("/logout", auth.RequireAuthentication(tokens), userHandler.Logout)

	categories := api.Group("/category", auth.RequireAuthentication(tokens))
	categories.POST("/", categoryHandler.Create)
	categories.PUT("/:id", categoryHandler.Edit)
	categories.DELETE("/:id", categoryHandler.Delete)
	categories.GET("/all", categoryHandler.GetAll)
	categories.GET("/:id", categoryHandler.GetById)

	transactions := api.Group("/transaction", auth.RequireAuthentication(tokens))
	transactions.POST("/", transactionHandler.Create)
	transactions.GET("/all", transactionHandler.GetAll)
	transactions.GET("/summary", transactionHandler.Summary)
	transactions.GET("/:id", transactionHandler.GetByID)
	transactions.PUT("/:id", transactionHandler.Update)
	transactions.DELETE("/:id", transactionHandler.Delete)

	recurringExpenses := api.Group("/recurring-expense", auth.RequireAuthentication(tokens))
	recurringExpenses.POST("/", recurringHandler.Create)
	recurringExpenses.GET("/all", recurringHandler.List)
	recurringExpenses.GET("/pending", recurringHandler.Pending)
	recurringExpenses.GET("/card-errors", recurringHandler.CardBillingErrors)
	recurringExpenses.POST("/process-card-due", recurringHandler.ProcessMyCardExpenses)
	recurringExpenses.POST("/:id/pay", recurringHandler.Pay)
	recurringExpenses.GET("/projection", recurringHandler.Projection)
	recurringExpenses.POST("/simulate", recurringHandler.Simulate)
	recurringExpenses.PUT("/:id", recurringHandler.Update)
	recurringExpenses.DELETE("/:id", recurringHandler.Delete)

	cards := api.Group("/card", auth.RequireAuthentication(tokens))
	cards.POST("/", cardHandler.Create)
	cards.GET("/all", cardHandler.List)
	cards.GET("/:id", cardHandler.Get)
	cards.PUT("/:id", cardHandler.Update)
	cards.DELETE("/:id", cardHandler.Deactivate)
	cards.POST("/:id/activate", cardHandler.Activate)
	cards.DELETE("/:id/permanent", cardHandler.DeleteCard)
	cards.GET("/:id/limit", cardHandler.Limit)
	cards.POST("/:id/purchases", cardHandler.CreatePurchase)
	cards.GET("/:id/purchases", cardHandler.Purchases)
	cards.GET("/:id/invoices", cardHandler.Invoices)
	cards.GET("/:id/invoices/current", cardHandler.CurrentInvoice)
	cards.GET("/:id/payments", cardHandler.CardPayments)
	purchases := api.Group("/credit-purchase", auth.RequireAuthentication(tokens))
	purchases.GET("/:id", cardHandler.Purchase)
	purchases.PUT("/:id", cardHandler.UpdatePurchase)
	purchases.DELETE("/:id", cardHandler.CancelPurchase)
	purchases.POST("/:id/refund", cardHandler.RefundPurchase)
	invoices := api.Group("/credit-invoice", auth.RequireAuthentication(tokens))
	invoices.GET("/:id", cardHandler.Invoice)
	invoices.POST("/:id/reopen", cardHandler.ReopenInvoice)
	invoices.GET("/:id/installments", cardHandler.Installments)
	invoices.GET("/:id/payments", cardHandler.Payments)
	invoices.POST("/:id/payments", cardHandler.PayInvoice)
	payments := api.Group("/credit-payment", auth.RequireAuthentication(tokens))
	payments.PUT("/:id", cardHandler.RevisePayment)
	payments.DELETE("/:id", cardHandler.DeletePayment)

	api.GET("/cron/recurring-cards", func(c *gin.Context) {
		secret := os.Getenv("CRON_SECRET")
		supplied := c.GetHeader("Authorization")
		if secret == "" || subtle.ConstantTimeCompare([]byte(supplied), []byte("Bearer "+secret)) != 1 {
			c.AbortWithStatus(http.StatusUnauthorized)
			return
		}
		if err := recurring.InitService(recurring.InitRepository(db)).ProcessDueCardExpenses(time.Now()); err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"error": "Não foi possível processar as cobranças."})
			return
		}
		c.Status(http.StatusNoContent)
	})
	api.GET("/health", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"message": "Server is on!"}) })
}

func corsMiddleware() gin.HandlerFunc {
	origins := allowedOrigins()
	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		if origin != "" && origins[origin] {
			c.Header("Access-Control-Allow-Origin", origin)
			c.Header("Vary", "Origin")
			c.Header("Access-Control-Allow-Credentials", "true")
		}
		if origin != "" && !origins[origin] && c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead && c.Request.Method != http.MethodOptions {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "origin not allowed"})
			return
		}
		if origin == "" && c.GetHeader("Sec-Fetch-Site") != "" && c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead && c.Request.Method != http.MethodOptions {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "origin required"})
			return
		}
		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Content-Type, Authorization, Idempotency-Key")
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

func allowedOrigins() map[string]bool {
	origins := map[string]bool{"http://localhost:3000": true}
	for _, origin := range strings.Split(os.Getenv("FRONTEND_ORIGINS"), ",") {
		if origin = strings.TrimRight(strings.TrimSpace(origin), "/"); origin != "" {
			origins[origin] = true
		}
	}
	return origins
}
