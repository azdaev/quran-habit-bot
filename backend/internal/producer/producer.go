package producer

import (
	"context"
	"fmt"
	"time"

	"github.com/azdaev/quran-habit-bot/backend/internal/models"
	"github.com/azdaev/quran-habit-bot/backend/internal/prayercache"
	"github.com/azdaev/quran-habit-bot/backend/internal/prayerschedule"
	"github.com/azdaev/quran-habit-bot/backend/internal/services"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/sirupsen/logrus"
)

type Producer struct {
	db               *pgxpool.Pool
	geocodingService services.Geocoder
	prayerCache      prayercache.Cache
	log              *logrus.Logger
}

func NewProducer(
	db *pgxpool.Pool,
	geocodingService services.Geocoder,
	prayerCache prayercache.Cache,
	log *logrus.Logger,
) *Producer {
	return &Producer{
		db:               db,
		geocodingService: geocodingService,
		prayerCache:      prayerCache,
		log:              log,
	}
}

func (p *Producer) Start(ctx context.Context) {
	// Create tasks on startup (catches up if midnight was missed).
	p.runTaskCreation(ctx)

	// Schedule daily task creation at midnight UTC.
	// This prevents chain-break: if rolling scheduling fails for a user,
	// the next midnight run recreates all tasks from scratch.
	for {
		now := time.Now().UTC()
		nextMidnight := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 10, 0, time.UTC) // 00:00:10 to avoid edge cases
		delay := nextMidnight.Sub(now)
		p.log.Infof("Next task creation scheduled in %v (at %s)", delay, nextMidnight.Format("15:04:05"))

		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
			p.runTaskCreation(ctx)
		}
	}
}

func (p *Producer) runTaskCreation(ctx context.Context) {
	failedCities, err := p.CreateTodayTasks(ctx)
	switch {
	case err != nil:
		p.log.Errorf("Failed to create tasks: %v", err)
	case len(failedCities) > 0:
		p.log.Warnf("Task creation completed with %d failed cities", len(failedCities))
	default:
		p.log.Info("Task creation complete")
	}

	if len(failedCities) > 0 {
		p.retryFailedCities(ctx, failedCities)
	}
}

// CreateTodayTasks creates prayer tasks for all active users.
// Returns a map of failed cities (city -> users) for retry, and an error for critical failures.
func (p *Producer) CreateTodayTasks(ctx context.Context) (map[string][]*models.User, error) {
	p.log.Info("Creating today's prayer tasks")

	usersByCity, err := p.getUsersByCity(ctx)
	if err != nil {
		return nil, fmt.Errorf("get users by city: %w", err)
	}

	totalUsers := 0
	for _, users := range usersByCity {
		totalUsers += len(users)
	}
	p.log.Infof("Found %d users across %d cities", totalUsers, len(usersByCity))

	// Cleanup old completed tasks (older than 7 days)
	weekAgo := time.Now().Add(-7 * 24 * time.Hour)
	if err := p.deleteCompletedTasks(ctx, weekAgo); err != nil {
		p.log.Errorf("Failed to cleanup old tasks: %v", err)
	}

	allTasks, failed := p.createTasksForCities(ctx, usersByCity)

	if len(allTasks) > 0 {
		if err := p.createPrayerTasks(ctx, allTasks); err != nil {
			return failed, fmt.Errorf("create prayer tasks: %w", err)
		}
	}
	p.log.Infof("Created %d prayer tasks for today (%d cities OK, %d failed)", len(allTasks), len(usersByCity)-len(failed), len(failed))

	return failed, nil
}

// createTasksForCities processes a map of cities and returns tasks + failed cities.
func (p *Producer) createTasksForCities(ctx context.Context, usersByCity map[string][]*models.User) ([]*models.PrayerTask, map[string][]*models.User) {
	var allTasks []*models.PrayerTask
	failed := make(map[string][]*models.User)

	for city, users := range usersByCity {
		var tasks []*models.PrayerTask
		var err error
		for attempt := 1; attempt <= 3; attempt++ {
			tasks, err = p.createTasksForCity(ctx, city, users)
			if err == nil {
				break
			}
			p.log.Warnf("Attempt %d/3 failed for city %s (%d users): %v", attempt, city, len(users), err)
			if attempt < 3 {
				select {
				case <-ctx.Done():
					return allTasks, failed
				case <-time.After(5 * time.Second):
				}
			}
		}
		if err != nil {
			failed[city] = users
			p.log.Errorf("All retries failed for city %s (%d users): %v", city, len(users), err)
			continue
		}
		allTasks = append(allTasks, tasks...)
	}

	return allTasks, failed
}

// retryFailedCities retries task creation for cities that failed during initial run.
// Uses exponential backoff: 2m, 5m, 10m, 15m, 15m... (max 10 rounds).
// Stops if context is cancelled or day changes (past midnight).
func (p *Producer) retryFailedCities(ctx context.Context, failed map[string][]*models.User) {
	backoffs := []time.Duration{2 * time.Minute, 5 * time.Minute, 10 * time.Minute, 15 * time.Minute}
	startDay := time.Now().UTC().Day()

	for round := 0; round < 10 && len(failed) > 0; round++ {
		delay := backoffs[len(backoffs)-1]
		if round < len(backoffs) {
			delay = backoffs[round]
		}

		p.log.Infof("Retry round %d/%d: waiting %v before retrying %d failed cities", round+1, 10, delay, len(failed))

		select {
		case <-ctx.Done():
			return
		case <-time.After(delay):
		}

		// Stop if day changed (past midnight)
		if time.Now().UTC().Day() != startDay {
			p.log.Info("Day changed, stopping retry loop — next startup will create new tasks")
			return
		}

		tasks, stillFailed := p.createTasksForCities(ctx, failed)
		if len(tasks) > 0 {
			if err := p.createPrayerTasks(ctx, tasks); err != nil {
				p.log.Errorf("Retry round %d: failed to insert tasks: %v", round+1, err)
				continue
			}
		}

		recovered := len(failed) - len(stillFailed)
		p.log.Infof("Retry round %d: recovered %d cities, %d still failing, created %d tasks", round+1, recovered, len(stillFailed), len(tasks))
		failed = stillFailed
	}

	if len(failed) > 0 {
		p.log.Errorf("Gave up on %d cities after all retry rounds", len(failed))
	}
}

func (p *Producer) RecreateUserTasks(ctx context.Context, userID int64) error {
	p.log.Infof("Recreating prayer tasks for user %d", userID)

	// Get user from database
	user, err := p.getUserByID(ctx, userID)
	if err != nil {
		return fmt.Errorf("get user by id: %w", err)
	}

	// Skip if user is not active or has no city
	if !user.IsActive || user.City == "" {
		p.log.Infof("Skipping task recreation for user %d: active=%v, city=%s", userID, user.IsActive, user.City)
		return nil
	}

	// Delete existing pending tasks for today
	if err := p.DeleteUserPendingTasks(ctx, userID); err != nil {
		return fmt.Errorf("delete user pending tasks: %w", err)
	}

	// Resolve coordinates via cities table (falls back to OpenWeather on miss).
	coords, err := p.geocodingService.GetCoordinates(ctx, user.City)
	if err != nil {
		return fmt.Errorf("get coordinates for city %s: %w", user.City, err)
	}
	lat, lng := coords.Lat, coords.Lng

	// Get the next upcoming occurrence of each prayer
	prayerMap, err := p.getUpcomingPrayers(ctx, lat, lng)
	if err != nil {
		return fmt.Errorf("get day prayers for city %s: %w", user.City, err)
	}

	// Create new tasks for user
	tasks := p.createTasksForUserFromMap(user, prayerMap)
	if len(tasks) == 0 {
		p.log.Infof("No new tasks to create for user %d", userID)
		return nil
	}

	// Save new tasks
	if err := p.createPrayerTasks(ctx, tasks); err != nil {
		return fmt.Errorf("create prayer tasks: %w", err)
	}

	p.log.Infof("Recreated %d prayer tasks for user %d", len(tasks), userID)
	return nil
}

func (p *Producer) createTasksForCity(ctx context.Context, city string, users []*models.User) ([]*models.PrayerTask, error) {
	// Resolve coordinates via cities table (falls back to OpenWeather on miss).
	coords, err := p.geocodingService.GetCoordinates(ctx, city)
	if err != nil {
		return nil, fmt.Errorf("get coordinates for city %s: %w", city, err)
	}
	lat, lng := coords.Lat, coords.Lng

	// Get the next upcoming occurrence of each prayer
	prayerMap, err := p.getUpcomingPrayers(ctx, lat, lng)
	if err != nil {
		return nil, fmt.Errorf("get day prayers for city %s: %w", city, err)
	}

	var tasks []*models.PrayerTask
	for _, user := range users {
		userTasks := p.createTasksForUserFromMap(user, prayerMap)
		tasks = append(tasks, userTasks...)
	}

	return tasks, nil
}

// getUpcomingPrayers returns, for each prayer, its next upcoming UTC time.
func (p *Producer) getUpcomingPrayers(ctx context.Context, lat, lng float64) (map[string]time.Time, error) {
	now := time.Now().UTC()
	prayerMap, err := prayerschedule.UpcomingPrayerTimes(ctx, p.prayerCache, lat, lng, now)
	if err != nil {
		return nil, err
	}
	return prayerMap, nil
}

// createTasksForUserFromMap creates prayer tasks from a map of prayerName -> UTC time.
// Only creates tasks for prayers that are enabled for the user.
func (p *Producer) createTasksForUserFromMap(user *models.User, prayerMap map[string]time.Time) []*models.PrayerTask {
	prayers := []struct {
		name models.PrayerName
		key  string
		mask int
	}{
		{models.PrayerFajr, "fajr", models.PrayerMaskFajr},
		{models.PrayerDhuhr, "dhuhr", models.PrayerMaskDhuhr},
		{models.PrayerAsr, "asr", models.PrayerMaskAsr},
		{models.PrayerMaghrib, "maghrib", models.PrayerMaskMaghrib},
		{models.PrayerIsha, "isha", models.PrayerMaskIsha},
	}

	var tasks []*models.PrayerTask
	now := time.Now().UTC()

	for _, prayer := range prayers {
		if user.EnabledPrayersMask&prayer.mask == 0 {
			continue
		}
		pTime, ok := prayerMap[prayer.key]
		if !ok || !pTime.After(now) {
			continue
		}
		tasks = append(tasks, &models.PrayerTask{
			UserID:        user.ID,
			ScheduledTime: pTime,
			PrayerName:    prayer.name,
			Status:        models.PrayerTaskStatusPending,
			CreatedAt:     now,
			UpdatedAt:     now,
		})
	}

	return tasks
}

// Database methods

func (p *Producer) getUsersByCity(ctx context.Context) (map[string][]*models.User, error) {
	query := `
		SELECT id, city, last_page, pages_per_prayer, language, is_active, enabled_prayers_mask, blocked_at
		FROM users
		WHERE blocked_at IS NULL AND is_active = TRUE AND city IS NOT NULL AND city != ''
		ORDER BY city`

	rows, err := p.db.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to query users by city: %w", err)
	}
	defer rows.Close()

	usersByCity := make(map[string][]*models.User)
	for rows.Next() {
		var user models.User
		if err := rows.Scan(&user.ID, &user.City, &user.LastPage, &user.PagesPerPrayer, &user.Language, &user.IsActive, &user.EnabledPrayersMask, &user.BlockedAt); err != nil {
			return nil, fmt.Errorf("failed to scan user: %w", err)
		}
		usersByCity[user.City] = append(usersByCity[user.City], &user)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating user rows: %w", err)
	}

	return usersByCity, nil
}

func (p *Producer) getUserByID(ctx context.Context, id int64) (*models.User, error) {
	var user models.User
	query := `SELECT id, city, last_page, pages_per_prayer, language, is_active, enabled_prayers_mask, blocked_at FROM users WHERE id = $1`

	err := p.db.QueryRow(ctx, query, id).Scan(
		&user.ID,
		&user.City,
		&user.LastPage,
		&user.PagesPerPrayer,
		&user.Language,
		&user.IsActive,
		&user.EnabledPrayersMask,
		&user.BlockedAt,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to get user by id: %w", err)
	}

	return &user, nil
}

func (p *Producer) createPrayerTasks(ctx context.Context, tasks []*models.PrayerTask) error {
	if len(tasks) == 0 {
		return nil
	}

	query := `
		INSERT INTO prayer_tasks (user_id, scheduled_time, prayer_name, status, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (user_id, scheduled_time, prayer_name) DO NOTHING`

	const batchSize = 500
	for i := 0; i < len(tasks); i += batchSize {
		end := i + batchSize
		if end > len(tasks) {
			end = len(tasks)
		}

		batch := &pgx.Batch{}
		for _, task := range tasks[i:end] {
			batch.Queue(query, task.UserID, task.ScheduledTime, task.PrayerName, task.Status, task.CreatedAt, task.UpdatedAt)
		}

		br := p.db.SendBatch(ctx, batch)
		for range tasks[i:end] {
			if _, err := br.Exec(); err != nil {
				br.Close()
				return fmt.Errorf("failed to create prayer task: %w", err)
			}
		}
		if err := br.Close(); err != nil {
			return fmt.Errorf("failed to close batch: %w", err)
		}
	}

	return nil
}

func (p *Producer) deleteCompletedTasks(ctx context.Context, before time.Time) error {
	query := `
		DELETE FROM prayer_tasks
		WHERE status IN ($1, $2, $3) AND updated_at < $4`

	_, err := p.db.Exec(ctx, query, models.PrayerTaskStatusCompleted, models.PrayerTaskStatusFailed, models.PrayerTaskStatusCancelled, before)
	if err != nil {
		return fmt.Errorf("failed to delete completed tasks: %w", err)
	}

	return nil
}

func (p *Producer) DeleteUserPendingTasks(ctx context.Context, userID int64) error {
	query := `
		DELETE FROM prayer_tasks
		WHERE user_id = $1 AND status = $2 AND scheduled_time > NOW()`

	result, err := p.db.Exec(ctx, query, userID, models.PrayerTaskStatusPending)
	if err != nil {
		return fmt.Errorf("failed to delete user pending tasks: %w", err)
	}

	rowsAffected := result.RowsAffected()
	if rowsAffected > 0 {
		p.log.Infof("Deleted %d pending tasks for user %d", rowsAffected, userID)
	}

	return nil
}
