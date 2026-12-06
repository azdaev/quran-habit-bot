package consumer

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/azdaev/quran-habit-bot/backend/internal/broadcastqueue"
	"github.com/azdaev/quran-habit-bot/backend/internal/models"
	"github.com/azdaev/quran-habit-bot/backend/internal/prayercache"
	"github.com/azdaev/quran-habit-bot/backend/internal/prayerqueue"
	"github.com/azdaev/quran-habit-bot/backend/internal/prayerschedule"
	"github.com/azdaev/quran-habit-bot/backend/internal/services"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/sirupsen/logrus"
	"golang.org/x/time/rate"
)

const (
	MaxRetries      = 3
	RetryDelay      = 30 * time.Second
	RateLimitPerSec = 30

	// StaleTaskCutoff is how far past its scheduled time a prayer reminder is
	// still worth sending. After downtime the queue holds reminders for prayers
	// that happened hours ago — delivering them late (fajr reminder at 20:00)
	// is noise, and the midnight producer recreates the chain anyway.
	StaleTaskCutoff = 2 * time.Hour
)

type Consumer struct {
	db               *pgxpool.Pool
	tasks            *prayerqueue.Store
	broadcastTasks   *broadcastqueue.Store
	notifier         BotNotifier
	prayerCache      prayercache.Cache
	geocodingService services.Geocoder
	rateLimiter      *rate.Limiter
	log              *logrus.Logger
}

type NotificationRequest struct {
	UserID     int64  `json:"user_id"`
	PrayerName string `json:"prayer_name,omitempty"`
}

type BroadcastSendRequest struct {
	UserID int64  `json:"user_id"`
	Text   string `json:"text"`
}

func NewConsumer(
	db *pgxpool.Pool,
	botURL string,
	prayerCache prayercache.Cache,
	geocodingService services.Geocoder,
	log *logrus.Logger,
) *Consumer {
	limiter := rate.NewLimiter(rate.Limit(RateLimitPerSec), RateLimitPerSec*2)
	return &Consumer{
		db:               db,
		tasks:            prayerqueue.New(db),
		broadcastTasks:   broadcastqueue.New(db),
		notifier:         newHTTPBotNotifier(botURL, &http.Client{Timeout: 10 * time.Second}),
		prayerCache:      prayerCache,
		geocodingService: geocodingService,
		rateLimiter:      limiter,
		log:              log,
	}
}

// newConsumerForTest creates a Consumer with fully injectable dependencies.
// Used only in tests.
func newConsumerForTest(
	db *pgxpool.Pool,
	notifier BotNotifier,
	cache prayercache.Cache,
	geocoder services.Geocoder,
	log *logrus.Logger,
) *Consumer {
	return &Consumer{
		db:               db,
		tasks:            prayerqueue.New(db),
		broadcastTasks:   broadcastqueue.New(db),
		notifier:         notifier,
		prayerCache:      cache,
		geocodingService: geocoder,
		rateLimiter:      rate.NewLimiter(rate.Limit(RateLimitPerSec), RateLimitPerSec*2),
		log:              log,
	}
}

func (c *Consumer) Start(ctx context.Context) {
	ticker := time.NewTicker(1 * time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := c.processTasks(ctx); err != nil {
				c.log.Errorf("Failed to process tasks: %v", err)
			}
			if err := c.processBroadcastTasks(ctx); err != nil {
				c.log.Errorf("Failed to process broadcast tasks: %v", err)
			}
		}
	}
}

func (c *Consumer) processTasks(ctx context.Context) error {
	if _, err := c.tasks.CancelIneligible(ctx); err != nil {
		return err
	}
	if err := c.cancelStaleTasks(ctx); err != nil {
		c.log.Errorf("Failed to cancel stale tasks: %v", err)
	}

	tasks, err := c.getPendingTasks(ctx, 1000)
	if err != nil {
		return fmt.Errorf("get pending tasks: %w", err)
	}
	if len(tasks) == 0 {
		return nil
	}
	c.log.Infof("Processing %d pending tasks", len(tasks))
	for _, task := range tasks {
		if err := c.processTask(ctx, task); err != nil {
			c.log.Errorf("Failed to process task %d: %v", task.ID, err)
		}
	}
	return nil
}

func (c *Consumer) processTask(ctx context.Context, task *models.PrayerTask) error {
	eligible, err := c.prayerTaskEligible(ctx, task)
	if err != nil {
		return err
	}
	if !eligible {
		return c.cancelIneligibleTask(ctx, task)
	}
	if err := c.rateLimiter.Wait(ctx); err != nil {
		return fmt.Errorf("rate limiter wait: %w", err)
	}

	err = c.notifier.SendPrayerNotification(task.UserID, string(task.PrayerName))
	if err != nil {
		attempts := task.Attempts + 1
		errorMsg := err.Error()

		if attempts >= MaxRetries {
			if updateErr := c.updateTask(ctx, task.ID, models.PrayerTaskStatusFailed, nil, &errorMsg, attempts); updateErr != nil {
				c.log.Errorf("Failed to update task %d to failed: %v", task.ID, updateErr)
			}
			c.log.Errorf("Task %d failed after %d attempts: %v", task.ID, attempts, err)
		} else {
			newScheduledTime := time.Now().Add(RetryDelay)
			if updateErr := c.updateTask(ctx, task.ID, models.PrayerTaskStatusPending, &newScheduledTime, &errorMsg, attempts); updateErr != nil {
				c.log.Errorf("Failed to schedule task %d for retry: %v", task.ID, updateErr)
			}
			c.log.Warnf("Task %d failed (attempt %d/%d), will retry in %v: %v", task.ID, attempts, MaxRetries, RetryDelay, err)
		}
		return err
	}

	// A Telegram forbidden response can mark the user blocked during delivery.
	// The bot handles that as a skip, so do not count it as a delivery.
	eligible, err = c.prayerTaskEligible(ctx, task)
	if err != nil {
		return err
	}
	if !eligible {
		return c.cancelIneligibleTask(ctx, task)
	}
	if err := c.updateTask(ctx, task.ID, models.PrayerTaskStatusCompleted, nil, nil, task.Attempts+1); err != nil {
		c.log.Errorf("Failed to update task %d to completed: %v", task.ID, err)
		return err
	}
	c.log.Debugf("Task %d completed successfully for user %d", task.ID, task.UserID)
	c.scheduleNextPrayer(ctx, task)
	return nil
}

func (c *Consumer) prayerTaskEligible(ctx context.Context, task *models.PrayerTask) (bool, error) {
	var eligible bool
	err := c.db.QueryRow(ctx, `SELECT is_active AND blocked_at IS NULL AND (enabled_prayers_mask & $2) <> 0
		FROM users WHERE id = $1`, task.UserID, task.PrayerName.Mask()).Scan(&eligible)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("read prayer eligibility: %w", err)
	}
	return eligible, nil
}

func (c *Consumer) cancelIneligibleTask(ctx context.Context, task *models.PrayerTask) error {
	reason := "user blocked, inactive, or prayer disabled"
	return c.updateTask(ctx, task.ID, models.PrayerTaskStatusCancelled, nil, &reason, task.Attempts)
}

func (c *Consumer) scheduleNextPrayer(ctx context.Context, task *models.PrayerTask) {
	var city string
	var enabledPrayersMask int
	if err := c.db.QueryRow(ctx,
		"SELECT city, enabled_prayers_mask FROM users WHERE id = $1 AND is_active AND blocked_at IS NULL", task.UserID).Scan(&city, &enabledPrayersMask); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return
		}
		c.log.Warnf("scheduleNextPrayer: failed to read user %d: %v", task.UserID, err)
		return
	}
	if city == "" {
		c.log.Warnf("scheduleNextPrayer: empty city for user %d", task.UserID)
		return
	}

	// Don't roll the chain forward for a prayer the user has since disabled.
	// This is the sole continuation point for the rolling chain, and the
	// producer's mask filter only governs fresh task creation — so without this
	// check a once-enabled prayer would reschedule itself forever.
	if enabledPrayersMask&task.PrayerName.Mask() == 0 {
		c.log.Debugf("scheduleNextPrayer: prayer %s disabled for user %d, stopping chain", task.PrayerName, task.UserID)
		return
	}

	coords, err := c.geocodingService.GetCoordinates(ctx, city)
	if err != nil {
		c.log.Warnf("scheduleNextPrayer: geocode %q for user %d: %v", city, task.UserID, err)
		return
	}
	lat, lng := coords.Lat, coords.Lng

	now := time.Now().UTC()
	prayerTime, err := prayerschedule.NextPrayerOccurrence(ctx, c.prayerCache, lat, lng, string(task.PrayerName), now)
	if err != nil {
		c.log.Warnf("scheduleNextPrayer: no upcoming %s occurrence found for user %d", task.PrayerName, task.UserID)
		return
	}

	_, err = c.db.Exec(ctx, `
		INSERT INTO prayer_tasks (user_id, prayer_name, scheduled_time, status, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $5)
		ON CONFLICT (user_id, scheduled_time, prayer_name) DO NOTHING`,
		task.UserID, task.PrayerName, prayerTime, models.PrayerTaskStatusPending, time.Now().UTC())
	if err != nil {
		c.log.Warnf("scheduleNextPrayer: failed to insert next task for user %d: %v", task.UserID, err)
		return
	}

	if time.Now().UTC().Day() >= 25 {
		prefetchCtx, prefetchCancel := context.WithTimeout(context.Background(), 2*time.Minute)
		go func() {
			defer prefetchCancel()
			c.prayerCache.PrefetchNextMonthIfNeeded(prefetchCtx, lat, lng)
		}()
	}
}

const broadcastTasksPerTick = 100

func (c *Consumer) processBroadcastTasks(ctx context.Context) error {
	tasks, err := c.broadcastTasks.Pending(ctx, broadcastTasksPerTick)
	if err != nil {
		return fmt.Errorf("get pending broadcast tasks: %w", err)
	}
	if len(tasks) == 0 {
		return nil
	}
	c.log.Infof("Processing %d pending broadcast tasks", len(tasks))
	for _, task := range tasks {
		if err := c.processBroadcastTask(ctx, task); err != nil {
			c.log.Errorf("Failed to process broadcast task %d: %v", task.ID, err)
		}
	}
	return nil
}

func (c *Consumer) processBroadcastTask(ctx context.Context, task *models.BroadcastTask) error {
	if err := c.rateLimiter.Wait(ctx); err != nil {
		return fmt.Errorf("rate limiter wait: %w", err)
	}

	err := c.notifier.SendBroadcast(task.UserID, task.MessageText)
	if err != nil {
		attempts := task.Attempts + 1
		errorMsg := err.Error()
		if attempts >= MaxRetries {
			if updateErr := c.broadcastTasks.Update(ctx, task.ID, models.BroadcastTaskStatusFailed, &errorMsg, attempts); updateErr != nil {
				c.log.Errorf("Failed to update broadcast task %d to failed: %v", task.ID, updateErr)
			}
			c.log.Errorf("Broadcast task %d failed after %d attempts: %v", task.ID, attempts, err)
		} else {
			if updateErr := c.broadcastTasks.Update(ctx, task.ID, models.BroadcastTaskStatusPending, &errorMsg, attempts); updateErr != nil {
				c.log.Errorf("Failed to update broadcast task %d for retry: %v", task.ID, updateErr)
			}
			c.log.Warnf("Broadcast task %d failed (attempt %d/%d), will retry: %v", task.ID, attempts, MaxRetries, err)
		}
		return err
	}

	if err := c.broadcastTasks.Update(ctx, task.ID, models.BroadcastTaskStatusCompleted, nil, task.Attempts+1); err != nil {
		c.log.Errorf("Failed to update broadcast task %d to completed: %v", task.ID, err)
		return err
	}
	c.log.Debugf("Broadcast task %d completed for user %d", task.ID, task.UserID)
	return nil
}

// cancelStaleTasks cancels pending tasks whose scheduled time is more than
// StaleTaskCutoff in the past, so a backlog accumulated during downtime is not
// delivered hours late. Retried tasks are unaffected: retries move
// scheduled_time forward.
func (c *Consumer) cancelStaleTasks(ctx context.Context) error {
	n, err := c.tasks.CancelStale(ctx, time.Now().UTC().Add(-StaleTaskCutoff))
	if err != nil {
		return err
	}
	if n > 0 {
		c.log.Warnf("Cancelled %d stale prayer tasks (scheduled more than %v ago)", n, StaleTaskCutoff)
	}
	return nil
}

func (c *Consumer) getPendingTasks(ctx context.Context, limit int) ([]*models.PrayerTask, error) {
	return c.tasks.Pending(ctx, limit)
}

func (c *Consumer) updateTask(ctx context.Context, taskID int64, status models.PrayerTaskStatus, scheduledTime *time.Time, errorMsg *string, attempts int) error {
	return c.tasks.Update(ctx, taskID, status, scheduledTime, errorMsg, attempts)
}
