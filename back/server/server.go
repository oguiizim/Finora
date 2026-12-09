package server

import (
	"context"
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
	categoryHandler := category.InitHandler(category.InitService(category.InitRepository(db)))
	transactionHandler := transaction.InitHandler(transaction.InitService(transaction.InitRepository(db)))
	recurringHandler := recurring.InitHandler(recurring.InitService(recurring.InitRepository(db)))
	userHandler := user.InitHandler(user.InitService(user.InitRepository(db), tokens))

	authRoutes := api.Group("/auth")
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
	recurringExpenses.POST("/:id/pay", recurringHandler.Pay)
	recurringExpenses.GET("/projection", recurringHandler.Projection)
	recurringExpenses.POST("/simulate", recurringHandler.Simulate)
	recurringExpenses.PUT("/:id", recurringHandler.Update)
	recurringExpenses.DELETE("/:id", recurringHandler.Delete)

	api.GET("/health", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"message": "Server is on!"}) })
}

func corsMiddleware() gin.HandlerFunc {
	origins := allowedOrigins()
	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		if origin != "" && origins[origin] {
			c.Header("Access-Control-Allow-Origin", origin)
			c.Header("Vary", "Origin")
		}
		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Content-Type, Authorization")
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
