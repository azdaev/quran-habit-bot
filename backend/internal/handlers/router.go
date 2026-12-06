package handlers

import (
	"quran-habit-backend/internal/middleware"
	"quran-habit-backend/internal/services"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/sirupsen/logrus"
)

func New(db *pgxpool.Pool, botToken string, geocodingService services.Geocoder, prayerCache CurrentPrayerLookup, taskManager TaskManager, log *logrus.Logger, redis HealthPinger) *gin.Engine {
	r := gin.Default()

	r.Use(corsMiddleware())
	r.GET("/health", healthCheckHandler(db, redis))
	r.GET("/live", func(c *gin.Context) { c.JSON(200, gin.H{"status": "ok"}) })

	userStore := NewPgxUserStore(db)
	userHandler := NewUserHandler(userStore, taskManager, geocodingService, log)
	taskHandler := NewTaskHandler(taskManager)
	streakHandler := NewStreakHandler(db)
	geocodingHandler := NewGeocodingHandler(geocodingService)
	prayerHandler := NewPrayerHandler(prayerCache, geocodingService)

	api := r.Group("/api/v1")
	api.Use(middleware.TelegramAuth(botToken))
	{
		user := api.Group("/user")
		{
			user.GET("/settings", userHandler.GetSettings)
			user.GET("/streak", streakHandler.GetUserStreak)
			user.PUT("/city", userHandler.UpdateCity)
			user.PUT("/language", userHandler.UpdateLanguage)
			user.PUT("/pages-per-prayer", userHandler.UpdatePagesPerPrayer)
			user.PUT("/active", userHandler.UpdateActive)
			user.PUT("/last-page", userHandler.UpdateLastPage)
			user.PUT("/enabled-prayers", userHandler.UpdateEnabledPrayers)
			user.PUT("/theme", userHandler.UpdateTheme)
		}
	}

	// Internal routes are accessible only on the Docker network; Caddy blocks
	// /internal and /internal/* on the public API host.
	internal := r.Group("/internal/v1")
	{
		internal.POST("/tasks/create-today", taskHandler.CreateTodayTasks)
		internal.GET("/geocoding", geocodingHandler.GetCoordinates)
		internal.GET("/prayer/current", prayerHandler.GetCurrent)
	}

	return r
}

func corsMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Writer.Header().Set("Access-Control-Allow-Origin", "*")
		c.Writer.Header().Set("Access-Control-Allow-Credentials", "true")
		c.Writer.Header().Set("Access-Control-Allow-Headers", "Content-Type, Content-Length, Accept-Encoding, X-CSRF-Token, Authorization, accept, origin, Cache-Control, X-Requested-With")
		c.Writer.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS, GET, PUT, DELETE, PATCH")

		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(204)
			return
		}

		c.Next()
	}
}
