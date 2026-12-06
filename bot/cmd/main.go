package main

import (
	"context"
	"crypto/tls"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/azdaev/quran-habit-bot/internal/clients/backend"
	"github.com/azdaev/quran-habit-bot/internal/clients/geocoding"
	"github.com/azdaev/quran-habit-bot/internal/repository"
	"github.com/azdaev/quran-habit-bot/internal/seed"
	"github.com/azdaev/quran-habit-bot/internal/service/broadcast"
	"github.com/azdaev/quran-habit-bot/internal/service/localization"
	"github.com/azdaev/quran-habit-bot/internal/service/onboarding"
	"github.com/azdaev/quran-habit-bot/internal/service/prayer"
	"github.com/azdaev/quran-habit-bot/internal/service/reading"
	"github.com/azdaev/quran-habit-bot/internal/service/stats"
	"github.com/azdaev/quran-habit-bot/internal/service/user"
	"github.com/azdaev/quran-habit-bot/internal/transport"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/sirupsen/logrus"
)

// parseAdminIDs reads ADMIN_USER_IDS (comma-separated) or fallback ADMIN_USER_ID from env and returns a set of admin Telegram user IDs.
func parseAdminIDs(logger *logrus.Logger) map[int64]struct{} {
	var adminIDs []int64
	if raw := strings.TrimSpace(os.Getenv("ADMIN_USER_IDS")); raw != "" {
		parts := strings.Split(raw, ",")
		for _, p := range parts {
			p = strings.TrimSpace(p)
			if p == "" {
				continue
			}
			id, err := strconv.ParseInt(p, 10, 64)
			if err != nil {
				logger.Fatalf("Invalid ADMIN_USER_IDS value %q: %v", p, err)
			}
			adminIDs = append(adminIDs, id)
		}
	}

	if len(adminIDs) == 0 {
		adminUserIDStr := os.Getenv("ADMIN_USER_ID")
		adminUserID, err := strconv.ParseInt(adminUserIDStr, 10, 64)
		if err != nil {
			logger.Fatalf("Invalid ADMIN_USER_ID: %v", err)
		}
		adminIDs = append(adminIDs, adminUserID)
	}

	adminIDMap := make(map[int64]struct{}, len(adminIDs))
	for _, id := range adminIDs {
		adminIDMap[id] = struct{}{}
	}
	logger.Infof("Loaded %d admin ID(s) for /broadcast and admin commands", len(adminIDMap))
	return adminIDMap
}

// runSeedMushaf parses the seed-mushaf flags and runs the seeder. The chat is
// only a conduit for obtaining file_ids; it defaults to ADMIN_USER_ID, read
// directly rather than from the admin set, because that set is a map and
// picking "the first" of it would not be deterministic.
func runSeedMushaf(ctx context.Context, args []string, bot seed.Sender, store seed.FileIDStore, logger *logrus.Logger) error {
	fs := flag.NewFlagSet("seed-mushaf", flag.ContinueOnError)
	dir := fs.String("dir", "assets/mushaf_pages", "directory holding page_N.png files")
	dark := fs.Bool("dark", false, "seed file_id_dark instead of file_id")
	force := fs.Bool("force", false, "re-upload pages that are already cached")
	chat := fs.Int64("chat", 0, "chat to upload through (default: ADMIN_USER_ID)")
	delay := fs.Duration("delay", 0, "pause between uploads (default 1s)")
	if err := fs.Parse(args); err != nil {
		return err
	}

	chatID := *chat
	if chatID == 0 {
		parsed, err := strconv.ParseInt(strings.TrimSpace(os.Getenv("ADMIN_USER_ID")), 10, 64)
		if err != nil {
			return fmt.Errorf("no --chat given and ADMIN_USER_ID is unusable: %w", err)
		}
		chatID = parsed
	}

	return seed.Mushaf(ctx, bot, store, logger, seed.Options{
		Dir:    *dir,
		Dark:   *dark,
		Force:  *force,
		ChatID: chatID,
		Delay:  *delay,
	})
}

func main() {
	logger := logrus.New()
	logger.SetFormatter(&logrus.JSONFormatter{})

	dbURL := fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=disable",
		os.Getenv("PG_USER"),
		os.Getenv("PG_PASSWORD"),
		os.Getenv("PG_HOST"),
		os.Getenv("PG_PORT"),
		os.Getenv("PG_DB_NAME"))

	poolConfig, err := pgxpool.ParseConfig(dbURL)
	if err != nil {
		logger.Fatalf("Error parsing database config: %v", err)
	}

	pool, err := pgxpool.NewWithConfig(context.Background(), poolConfig)
	if err != nil {
		logger.Fatalf("Error connecting to database: %v", err)
	}
	defer pool.Close()

	httpClient := &http.Client{
		Transport: &http.Transport{
			TLSNextProto: make(map[string]func(string, *tls.Conn) http.RoundTripper),
			Proxy:        http.ProxyFromEnvironment,
		},
	}
	apiEndpoint := tgbotapi.APIEndpoint
	if apiBase := os.Getenv("BOT_API_BASE"); apiBase != "" {
		apiEndpoint = apiBase + "/bot%s/%s"
	}
	bot, err := tgbotapi.NewBotAPIWithClient(os.Getenv("BOT_TOKEN"), apiEndpoint, httpClient)
	if err != nil {
		logger.Fatal("Error creating bot: ", err)
	}

	adminIDMap := parseAdminIDs(logger)

	repo := repository.NewRepository(pool, logger)

	// `seed-mushaf` refills mushaf_file_ids by uploading the page images once.
	// It lives here rather than in scripts/ so it reuses this exact setup: the
	// same idempotent SaveFileID, and the same HTTP client — without
	// ProxyFromEnvironment above, a standalone script would hang on its first
	// Telegram call from the production host.
	if len(os.Args) > 1 && os.Args[1] == "seed-mushaf" {
		if err := runSeedMushaf(context.Background(), os.Args[2:], bot, repo, logger); err != nil {
			logger.Fatalf("seed-mushaf: %v", err)
		}
		return
	}
	userService := user.NewService(repo, logger)
	geocodingClient := geocoding.NewClient(os.Getenv("BACKEND_URL"))

	localizationService := localization.NewService()
	readingService := reading.NewService(repo)

	statsService, err := stats.NewService(repo, logger)
	if err != nil {
		logger.Fatalf("Error creating stats service: %v", err)
	}

	broadcastService := broadcast.NewService(repo)

	// Create backend client
	backendClient := backend.NewClient(os.Getenv("BACKEND_URL"))

	// Create prayer service
	prayerService := prayer.NewService(geocodingClient, logger)

	// Create onboarding service
	onboardingService := onboarding.NewService()

	// Direct https URL of the settings Mini App. Reply-keyboard web_app buttons
	// need the app itself, not the t.me deep link.
	miniAppURL := os.Getenv("MINIAPP_URL")
	if miniAppURL == "" {
		logger.Fatal("MINIAPP_URL is required: the https URL of the settings Mini App")
	}
	richEnabled := os.Getenv("RICH_MESSAGES") != "0"

	handler := transport.NewHandler(
		bot,
		userService,
		localizationService,
		readingService,
		prayerService,
		statsService,
		backendClient,
		onboardingService,
		repo,
		broadcastService,
		adminIDMap,
		miniAppURL,
		richEnabled,
		logger,
	)

	// Create API handler for receiving notifications from backend and broadcast-send
	apiHandler := transport.NewAPIHandler(handler, handler, logger, pool)

	// Start API server in background
	apiPort := os.Getenv("API_PORT")
	if apiPort == "" {
		apiPort = "8080"
	}
	go apiHandler.StartAPIServer(apiPort)

	// SIGTERM/SIGINT stop the jobs and close the update channel, so Start returns.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	go func() {
		<-ctx.Done()
		bot.StopReceivingUpdates()
	}()

	// Start re-engagement job (runs daily at 10:00 AM)
	go handler.RunReengagementJob(ctx, 10)

	// Start weekly summary job (runs Sunday at 8 PM)
	go handler.RunWeeklySummaryJob(ctx, time.Sunday, 20)

	logger.Info("Bot started")
	handler.Start()
	logger.Info("Bot stopped")
}
