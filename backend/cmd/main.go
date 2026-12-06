package main

import (
	"context"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/azdaev/quran-habit-bot/backend/internal/clients"
	"github.com/azdaev/quran-habit-bot/backend/internal/consumer"
	"github.com/azdaev/quran-habit-bot/backend/internal/database"
	"github.com/azdaev/quran-habit-bot/backend/internal/handlers"
	"github.com/azdaev/quran-habit-bot/backend/internal/prayercache"
	"github.com/azdaev/quran-habit-bot/backend/internal/producer"
	redisclient "github.com/azdaev/quran-habit-bot/backend/internal/redis"
	"github.com/azdaev/quran-habit-bot/backend/internal/services"
	"github.com/azdaev/quran-habit-bot/backend/internal/snapshots"

	"github.com/sirupsen/logrus"
)

func main() {
	logger := logrus.New()
	logger.SetFormatter(&logrus.JSONFormatter{})

	// Validate required environment variables first
	botToken := os.Getenv("BOT_TOKEN")
	if botToken == "" {
		logger.Fatal("BOT_TOKEN environment variable is required")
	}

	dbConfig := database.Config{
		Host:     os.Getenv("PG_HOST"),
		Port:     os.Getenv("PG_PORT"),
		User:     os.Getenv("PG_USER"),
		Password: os.Getenv("PG_PASSWORD"),
		DBName:   os.Getenv("PG_DB_NAME"),
	}

	db, err := database.NewPostgresPool(dbConfig)
	if err != nil {
		logger.Fatalf("Failed to connect to database: %v", err)
	}
	defer db.Close()

	redisClient, err := redisclient.NewClient()
	if err != nil {
		logger.Fatalf("Failed to connect to Redis: %v", err)
	}
	defer redisClient.Close()

	// Initialize clients
	geocodingClient := clients.NewGeocodingClient(os.Getenv("OPENWEATHER_API_KEY"))

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer cancel()

	// Cities table is the canonical (city → coords) store; geocoding service
	// reads from it first and populates it on misses from OpenWeather.
	citiesService := services.NewCitiesService(db)
	geocodingService := services.NewGeocodingService(citiesService, geocodingClient, logger)

	// Initialize prayer cache with Redis + in-memory map
	pc := prayercache.NewPrayerCache(redisClient, logger)

	// Create producer for task scheduling
	taskProducer := producer.NewProducer(db, geocodingService, pc, logger)

	// Create consumer for task processing
	botURL := os.Getenv("BOT_URL")
	if botURL == "" {
		botURL = "http://bot:8080" // Default for docker-compose
	}
	taskConsumer := consumer.NewConsumer(db, botURL, pc, geocodingService, logger)

	snapshotRecorder := snapshots.NewRecorder(db, logger)

	// Setup HTTP router (start serving health checks immediately)
	router := handlers.New(db, botToken, geocodingService, pc, taskProducer, logger, redisClient)
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	go func() {
		logger.Infof("Backend server starting on port %s", port)
		if err := router.Run(":" + port); err != nil {
			logger.Fatalf("Failed to start server: %v", err)
		}
	}()

	// Backfill IANA timezones for any city row missing one, so streak/daily
	// queries can bucket reads by the user's local day instead of UTC.
	if n, err := citiesService.BackfillTimezones(ctx); err != nil {
		logger.Warnf("Failed to backfill city timezones: %v", err)
	} else if n > 0 {
		logger.Infof("Backfilled timezones for %d cities", n)
	}

	// WarmUp prayer cache synchronously before starting producer. Locations
	// come from the cities table — populated lazily by GeocodingService on
	// the producer's first pass over each city.
	cities, err := citiesService.ListAll(ctx)
	if err != nil {
		logger.Warnf("Failed to list cities for prayer cache warmup: %v", err)
	} else {
		locations := make([]prayercache.Location, 0, len(cities))
		for _, cty := range cities {
			locations = append(locations, prayercache.Location{Lat: cty.Lat, Lng: cty.Lng})
		}
		warmupCtx, warmupCancel := context.WithTimeout(ctx, 3*time.Minute)
		pc.WarmUp(warmupCtx, locations)
		warmupCancel()
	}

	// Start producer (after warmup), consumer, and snapshot recorder
	var wg sync.WaitGroup
	wg.Add(3)
	go func() { defer wg.Done(); taskProducer.Start(ctx) }()
	go func() { defer wg.Done(); taskConsumer.Start(ctx) }()
	go func() { defer wg.Done(); snapshotRecorder.Start(ctx) }()

	// Block until shutdown signal, then wait for in-flight work
	<-ctx.Done()
	logger.Info("Shutting down gracefully...")
	wg.Wait()
}
