package transport

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/azdaev/quran-habit-bot/internal/clients/backend"
	"github.com/azdaev/quran-habit-bot/internal/model"
	"github.com/azdaev/quran-habit-bot/internal/service/broadcast"
	"github.com/azdaev/quran-habit-bot/internal/service/localization"
	"github.com/azdaev/quran-habit-bot/internal/service/onboarding"
	"github.com/azdaev/quran-habit-bot/internal/service/prayer"
	"github.com/azdaev/quran-habit-bot/internal/service/reading"
	"github.com/azdaev/quran-habit-bot/internal/service/stats"
	usersvc "github.com/azdaev/quran-habit-bot/internal/service/user"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"github.com/sirupsen/logrus"
)

const (
	UpdateTimeout  = 30
	ContextTimeout = 10 * time.Second
)

// FileIDCache provides cached Telegram file_ids for mushaf pages, per theme
// (dark) and media kind (photo or document).
type FileIDCache interface {
	GetFileIDs(ctx context.Context, pageNumbers []int, dark, photo bool) (map[int]string, error)
	SaveFileID(ctx context.Context, pageNumber int, fileID string, dark, photo bool) error
}

type Handler struct {
	log                 *logrus.Logger
	bot                 *tgbotapi.BotAPI
	userService         *usersvc.Service
	localizationService *localization.Service
	readingService      *reading.Service
	prayerService       *prayer.Service
	statsService        *stats.Service
	backendClient       *backend.Client
	onboardingService   *onboarding.Service
	fileIDCache         FileIDCache
	broadcastService    *broadcast.Service
	broadcastMu         sync.RWMutex
	broadcastSessions   map[int64]*broadcastSession
	confirmGuard        *confirmGuard
	adminUserIDs        map[int64]struct{}
	miniAppURL          string // direct https URL of the settings Mini App, for web_app buttons
	richEnabled         bool   // send rich messages (Bot API 10.1) where the bot has a rich variant
}

type broadcastSession struct {
	Segment      broadcast.Segment
	Text         string
	RecipientIDs []int64
}

func NewHandler(
	bot *tgbotapi.BotAPI,
	userService *usersvc.Service,
	localizationService *localization.Service,
	readingService *reading.Service,
	prayerService *prayer.Service,
	statsService *stats.Service,
	backendClient *backend.Client,
	onboardingService *onboarding.Service,
	fileIDCache FileIDCache,
	broadcastService *broadcast.Service,
	adminUserIDs map[int64]struct{},
	miniAppURL string,
	richEnabled bool,
	log *logrus.Logger,
) *Handler {
	h := &Handler{
		bot:                 bot,
		userService:         userService,
		localizationService: localizationService,
		readingService:      readingService,
		prayerService:       prayerService,
		statsService:        statsService,
		backendClient:       backendClient,
		onboardingService:   onboardingService,
		fileIDCache:         fileIDCache,
		broadcastService:    broadcastService,
		broadcastSessions:   make(map[int64]*broadcastSession),
		confirmGuard:        newConfirmGuard(),
		adminUserIDs:        adminUserIDs,
		miniAppURL:          miniAppURL,
		richEnabled:         richEnabled,
		log:                 log,
	}

	if err := h.setupBotCommands(); err != nil {
		h.log.Errorf("Failed to setup bot commands: %v", err)
	}

	return h
}

func (h *Handler) isAdmin(userID int64) bool {
	if h.adminUserIDs == nil {
		return false
	}
	_, ok := h.adminUserIDs[userID]
	return ok
}

func (h *Handler) Start() {
	updateConfig := tgbotapi.NewUpdate(0)
	updateConfig.Timeout = UpdateTimeout

	updates := h.bot.GetUpdatesChan(updateConfig)

	// ponytail: one goroutine per update; add a worker pool if update bursts grow large.
	for update := range updates {
		go func(u tgbotapi.Update) {
			if err := h.HandleUpdate(u); err != nil {
				h.logUpdateError(u, err)
			}
		}(update)
	}
}

// resolveTheme returns true if dark pages should be sent for this user and prayer.
func resolveTheme(user *model.User, prayerName string) bool {
	switch user.Theme {
	case model.ThemeDark:
		return true
	case model.ThemeLight:
		return false
	default: // auto
		return prayerName == "fajr" || prayerName == "maghrib" || prayerName == "isha"
	}
}

// currentPrayerForUser returns the prayer most-recently-passed for the user's city,
// suitable for passing to resolveTheme. Returns "" when no lookup is meaningful
// (explicit theme, no city) or when the backend call fails — resolveTheme treats
// "" as a light hint, which matches the auto-theme daytime default.
func (h *Handler) currentPrayerForUser(ctx context.Context, user *model.User) string {
	if user.Theme == model.ThemeDark || user.Theme == model.ThemeLight || user.City == "" {
		return ""
	}
	lookupCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	name, err := h.backendClient.GetCurrentPrayer(lookupCtx, user.City)
	if err != nil {
		h.log.Warnf("currentPrayerForUser: backend lookup failed for user %d: %v", user.ID, err)
		return ""
	}
	return name
}

func (h *Handler) logUpdateError(update tgbotapi.Update, err error) {
	var userID int64
	var action string

	if update.CallbackQuery != nil {
		userID = update.CallbackQuery.From.ID
		action = "callback:" + update.CallbackQuery.Data
	} else if update.Message != nil {
		userID = update.Message.From.ID
		action = update.Message.Text
	}

	h.log.WithField("user_id", userID).WithField("action", action).Errorf("Error handling update: %v", err)
}

func (h *Handler) setupBotCommands() error {
	commands := []tgbotapi.BotCommand{
		{
			Command:     "start",
			Description: "🚀 Начать / Start / Boshlash",
		},
		{
			Command:     "read",
			Description: "📖 Читать / Read / O'qish",
		},
		{
			Command:     "stats",
			Description: "📊 Статистика / Stats / Statistika",
		},
	}

	setCommands := tgbotapi.NewSetMyCommands(commands...)
	_, err := h.bot.Request(setCommands)
	if err != nil {
		return err
	}

	h.log.Info("Bot commands menu configured successfully")
	return nil
}

func (h *Handler) handleScheduleTasks(ctx context.Context, update tgbotapi.Update) error {
	userID := update.Message.From.ID

	h.log.Infof("Schedule tasks command received from user %d", userID)

	// Check if user is admin
	if !h.isAdmin(userID) {
		h.log.Warnf("Access denied for non-admin user %d", userID)
		return h.sendMessage(ctx, userID, "❌ Access denied. Admin only command.")
	}

	// Send initial message
	if err := h.sendMessage(ctx, userID, "🔄 Начинаю создание задач..."); err != nil {
		h.log.Errorf("Failed to send initial message: %v", err)
	}

	// Call backend API to create tasks
	h.log.Info("Calling backend to create today's tasks")
	if err := h.backendClient.CreateTodayTasks(); err != nil {
		h.log.Errorf("Failed to create tasks via backend: %v", err)
		errorMsg := fmt.Sprintf("❌ Failed to create tasks: %s", err.Error())
		return h.sendMessage(ctx, userID, errorMsg)
	}

	h.log.Info("Backend API call completed successfully")
	return h.sendMessage(ctx, userID, "✅ Tasks created successfully!")
}

// HandlePrayerTime implements consumer.PrayerHandler interface
func (h *Handler) HandlePrayerTime(ctx context.Context, userID int64) error {
	return h.HandlePrayerTimeWithName(ctx, userID, "")
}

// HandlePrayerTimeWithName handles prayer notifications with prayer name awareness
func (h *Handler) HandlePrayerTimeWithName(ctx context.Context, userID int64, prayerName string) error {
	user, err := h.loadPrayerNotificationUser(ctx, userID)
	if err != nil {
		return err
	}
	if user == nil {
		return nil
	}

	ready, err := h.ensurePrayerNotificationReady(ctx, user)
	if err != nil {
		return err
	}
	if !ready {
		return nil
	}

	return h.sendPrayerReadingPrompt(ctx, user, prayerName)
}
