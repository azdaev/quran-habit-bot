package middleware

import (
	"log"
	"net/http"
	"strings"

	"quran-habit-backend/pkg/telegram"

	"github.com/gin-gonic/gin"
)

// TelegramAuth creates a middleware for Telegram Web App authentication
func TelegramAuth(botToken string) gin.HandlerFunc {
	return func(c *gin.Context) {
		// Log incoming request for debugging
		log.Printf("[TelegramAuth] %s %s from %s", c.Request.Method, c.Request.URL.Path, c.ClientIP())

		// Skip authentication for OPTIONS requests (CORS preflight)
		if c.Request.Method == "OPTIONS" {
			log.Printf("[TelegramAuth] Skipping auth for OPTIONS request")
			c.Next()
			return
		}

		// Get Authorization header
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" {
			log.Printf("[TelegramAuth] Missing Authorization header")
			c.JSON(http.StatusUnauthorized, gin.H{
				"error": "Authorization header is required",
			})
			c.Abort()
			return
		}

		// Extract init data from header
		// Expected format: "tma <initData>"
		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) != 2 || parts[0] != "tma" {
			c.JSON(http.StatusUnauthorized, gin.H{
				"error": "Invalid authorization format. Expected: 'tma <initData>'",
			})
			c.Abort()
			return
		}

		initData := parts[1]

		// Validate init data
		webAppData, err := telegram.ValidateInitData(initData, botToken)
		if err != nil {
			log.Printf("[TelegramAuth] Validation failed: %v", err)
			c.JSON(http.StatusUnauthorized, gin.H{
				"error": "Invalid Telegram authentication: " + err.Error(),
			})
			c.Abort()
			return
		}

		// Store user ID in context
		c.Set("userID", webAppData.User.ID)
		c.Set("telegramUser", webAppData.User)

		log.Printf("[TelegramAuth] Authenticated user ID: %d", webAppData.User.ID)
		c.Next()
	}
}

// GetUserID gets the authenticated user ID from context
func GetUserID(c *gin.Context) (int64, bool) {
	userID, exists := c.Get("userID")
	if !exists {
		return 0, false
	}

	id, ok := userID.(int64)
	return id, ok
}
