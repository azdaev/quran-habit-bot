package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/azdaev/quran-habit-bot/internal/model"
	"github.com/azdaev/quran-habit-bot/internal/mushafmedia"
	"github.com/azdaev/quran-habit-bot/internal/service/reading"
	"github.com/azdaev/quran-habit-bot/readingday"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/sirupsen/logrus"
)

type Repository struct {
	pool       *pgxpool.Pool
	log        *logrus.Logger
	readingDay *readingday.Store
}

func NewRepository(pool *pgxpool.Pool, log *logrus.Logger) *Repository {
	return &Repository{
		pool:       pool,
		log:        log,
		readingDay: readingday.New(pool),
	}
}

func (r *Repository) CreateUser(ctx context.Context, user *model.User) error {
	query := `
		INSERT INTO users (id, city)
		VALUES ($1, $2)`

	_, err := r.pool.Exec(ctx, query, user.ID, user.City)
	if err != nil {
		return fmt.Errorf("failed to create user: %w", err)
	}

	return nil
}

func (r *Repository) UpdateUser(ctx context.Context, user *model.User) error {
	query := `
		UPDATE users
		SET city = $1, last_page = $2, pages_per_prayer = $3, enabled_prayers_mask = $4, updated_at = NOW()
		WHERE id = $5`

	result, err := r.pool.Exec(
		ctx,
		query,
		user.City,
		user.LastPage,
		user.PagesPerPrayer,
		user.EnabledPrayersMask,
		user.ID,
	)
	if err != nil {
		return fmt.Errorf("failed to update user: %w", err)
	}

	if result.RowsAffected() == 0 {
		return fmt.Errorf("user not found")
	}

	return nil
}

func (r *Repository) GetUserByID(ctx context.Context, id int64) (*model.User, error) {
	var user model.User
	query := `SELECT id, city, last_page, pages_per_prayer, language, is_active, enabled_prayers_mask, blocked_at, theme FROM users WHERE id = $1`

	err := r.pool.QueryRow(ctx, query, id).Scan(
		&user.ID,
		&user.City,
		&user.LastPage,
		&user.PagesPerPrayer,
		&user.Language,
		&user.IsActive,
		&user.EnabledPrayersMask,
		&user.BlockedAt,
		&user.Theme,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, pgx.ErrNoRows
		}
		return nil, fmt.Errorf("failed to get user by id: %w", err)
	}

	return &user, nil
}

func (r *Repository) GetAllCities(ctx context.Context) ([]string, error) {
	query := `
		SELECT DISTINCT city
		FROM users
	`

	rows, err := r.pool.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to query unique cities: %w", err)
	}
	defer rows.Close()

	var cities []string
	for rows.Next() {
		var city string
		if err := rows.Scan(&city); err != nil {
			return nil, fmt.Errorf("failed to scan city: %w", err)
		}
		cities = append(cities, city)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating city rows: %w", err)
	}

	return cities, nil
}

func (r *Repository) GetAllUsers(ctx context.Context) ([]*model.User, error) {
	query := `
		SELECT id, city, last_page, pages_per_prayer, language, is_active, enabled_prayers_mask, blocked_at
		FROM users
		WHERE blocked_at IS NULL
	`

	rows, err := r.pool.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to query users: %w", err)
	}
	defer rows.Close()

	var users []*model.User
	for rows.Next() {
		var user model.User
		if err := rows.Scan(&user.ID, &user.City, &user.LastPage, &user.PagesPerPrayer, &user.Language, &user.IsActive, &user.EnabledPrayersMask, &user.BlockedAt); err != nil {
			return nil, fmt.Errorf("failed to scan user: %w", err)
		}
		users = append(users, &user)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating user rows: %w", err)
	}

	return users, nil
}

// GetActiveNonBlockedUserIDs returns IDs of all active, non-blocked users.
func (r *Repository) GetActiveNonBlockedUserIDs(ctx context.Context) ([]int64, error) {
	query := `
		SELECT id FROM users
		WHERE blocked_at IS NULL AND is_active = TRUE
		ORDER BY id`

	rows, err := r.pool.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to query active non-blocked user ids: %w", err)
	}
	defer rows.Close()

	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("failed to scan user id: %w", err)
		}
		ids = append(ids, id)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating user rows: %w", err)
	}

	return ids, nil
}

// GetUserIDsWithoutCity returns IDs of users who have not blocked the bot and have no city set.
func (r *Repository) GetUserIDsWithoutCity(ctx context.Context) ([]int64, error) {
	query := `
		SELECT id FROM users
		WHERE blocked_at IS NULL AND is_active = TRUE AND (city IS NULL OR city = '')
		ORDER BY id`

	rows, err := r.pool.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to query users without city: %w", err)
	}
	defer rows.Close()

	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("failed to scan user id: %w", err)
		}
		ids = append(ids, id)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating user rows: %w", err)
	}

	return ids, nil
}

// CreateBroadcastTasks inserts one pending broadcast task per recipient.
func (r *Repository) CreateBroadcastTasks(ctx context.Context, recipientIDs []int64, text string) error {
	if len(recipientIDs) == 0 {
		return nil
	}

	query := `
		INSERT INTO broadcast_tasks (user_id, message_text, status, created_at, updated_at)
		VALUES ($1, $2, 'pending', NOW(), NOW())`

	batch := &pgx.Batch{}
	for _, uid := range recipientIDs {
		batch.Queue(query, uid, text)
	}

	br := r.pool.SendBatch(ctx, batch)
	defer func() {
		_ = br.Close()
	}()

	for i := 0; i < len(recipientIDs); i++ {
		if _, err := br.Exec(); err != nil {
			return fmt.Errorf("failed to insert broadcast task for user %d: %w", recipientIDs[i], err)
		}
	}

	return nil
}

func (r *Repository) UpdateUserLastPage(ctx context.Context, id int64, lastPage int) error {
	if lastPage < reading.MinPageNumber || lastPage > reading.MaxPageNumber {
		return fmt.Errorf("invalid page number: must be between %d and %d", reading.MinPageNumber, reading.MaxPageNumber)
	}

	query := `
		UPDATE users
		SET last_page = $1, updated_at = NOW()
		WHERE id = $2`

	result, err := r.pool.Exec(ctx, query, lastPage, id)
	if err != nil {
		return fmt.Errorf("failed to update user last page: %w", err)
	}

	if result.RowsAffected() == 0 {
		return fmt.Errorf("user not found")
	}

	return nil
}

func (r *Repository) UpdateUserPagesPerPrayer(ctx context.Context, id int64, pagesPerPrayer int) error {
	if pagesPerPrayer < reading.MinPagesPerPrayer || pagesPerPrayer > reading.MaxPagesPerPrayer {
		return fmt.Errorf("invalid pages per prayer: must be between %d and %d", reading.MinPagesPerPrayer, reading.MaxPagesPerPrayer)
	}

	query := `
		UPDATE users
		SET pages_per_prayer = $1, updated_at = NOW()
		WHERE id = $2`

	result, err := r.pool.Exec(ctx, query, pagesPerPrayer, id)
	if err != nil {
		return fmt.Errorf("failed to update user pages per prayer: %w", err)
	}

	if result.RowsAffected() == 0 {
		return fmt.Errorf("user not found")
	}

	return nil
}

func (r *Repository) IncrementLastPage(ctx context.Context, id int64) error {
	query := fmt.Sprintf(`
		UPDATE users
		SET last_page = CASE
			WHEN last_page + pages_per_prayer > %d THEN 1
			ELSE last_page + pages_per_prayer
		END,
		updated_at = NOW()
		WHERE id = $1`, reading.MaxPageNumber)

	_, err := r.pool.Exec(ctx, query, id)
	if err != nil {
		return fmt.Errorf("failed to increment last page: %w", err)
	}

	return nil
}

// IncrementLastPageBy advances the reading position by n and returns the new
// position plus whether that advance completed a khatm.
//
// Position, circle accumulator and khatm counter move in one statement so they
// can never disagree, and the FOR UPDATE serialises concurrent confirmations —
// a double tap on the confirm button cannot award two khatms for one wrap.
//
// A khatm is a wrap past the last page with a full Quran's worth of confirmed
// pages read inside that circle. Anyone who started mid-mushaf accumulates less
// than that before wrapping, so their partial first pass never counts; editing
// last_page in the WebApp moves position without touching the accumulator, so
// it cannot manufacture one either.
func (r *Repository) IncrementLastPageBy(ctx context.Context, id int64, n int) (int, bool, error) {
	query := fmt.Sprintf(`
		WITH prev AS (
			SELECT id, last_page, pages_this_circle
			FROM users
			WHERE id = $1
			FOR UPDATE
		)
		UPDATE users u
		SET last_page = CASE
				WHEN p.last_page + $2 > %[1]d THEN 1
				ELSE p.last_page + $2
			END,
			pages_this_circle = CASE
				WHEN p.last_page + $2 > %[1]d THEN 0
				ELSE p.pages_this_circle + $2
			END,
			khatm_count = u.khatm_count + CASE
				WHEN p.last_page + $2 > %[1]d AND p.pages_this_circle + $2 >= %[2]d THEN 1
				ELSE 0
			END,
			updated_at = NOW()
		FROM prev p
		WHERE u.id = p.id
		RETURNING u.last_page, (p.last_page + $2 > %[1]d AND p.pages_this_circle + $2 >= %[2]d)`,
		reading.MaxPageNumber, reading.TotalQuranPages)

	var newLastPage int
	var khatmCompleted bool
	if err := r.pool.QueryRow(ctx, query, id, n).Scan(&newLastPage, &khatmCompleted); err != nil {
		return 0, false, fmt.Errorf("failed to increment last page by %d: %w", n, err)
	}

	return newLastPage, khatmCompleted, nil
}

func (r *Repository) UpdateUserLanguage(ctx context.Context, id int64, language string) error {
	query := `
		UPDATE users
		SET language = $1, updated_at = NOW()
		WHERE id = $2`

	result, err := r.pool.Exec(ctx, query, language, id)
	if err != nil {
		return fmt.Errorf("failed to update user language: %w", err)
	}

	if result.RowsAffected() == 0 {
		return fmt.Errorf("user not found")
	}

	return nil
}

func (r *Repository) TrackReading(ctx context.Context, userID int64, pagesReceived int, pagesRead int) error {
	query := `
		INSERT INTO user_confirmed_read (user_id, pages_received, pages_read)
		VALUES ($1, $2, $3)`

	_, err := r.pool.Exec(ctx, query, userID, pagesReceived, pagesRead)
	if err != nil {
		return fmt.Errorf("failed to track reading: %w", err)
	}

	return nil
}

func (r *Repository) SetUserActive(ctx context.Context, id int64, isActive bool) error {
	query := `
		UPDATE users
		SET is_active = $1, updated_at = NOW()
		WHERE id = $2`

	result, err := r.pool.Exec(ctx, query, isActive, id)
	if err != nil {
		return fmt.Errorf("failed to update user active status: %w", err)
	}

	if result.RowsAffected() == 0 {
		return fmt.Errorf("user not found")
	}

	return nil
}

func (r *Repository) SetUserBlocked(ctx context.Context, id int64, isBlocked bool) error {
	query := `
		UPDATE users
		SET blocked_at = CASE WHEN $1 = TRUE THEN NOW() ELSE NULL END,
		    updated_at = NOW()
		WHERE id = $2`

	result, err := r.pool.Exec(ctx, query, isBlocked, id)
	if err != nil {
		return fmt.Errorf("failed to update user blocked status: %w", err)
	}

	if result.RowsAffected() == 0 {
		return fmt.Errorf("user not found")
	}

	return nil
}

func (r *Repository) GetReadingActivity(ctx context.Context, userID int64) (map[time.Time]int, error) {
	return r.readingDay.ReadingActivity(ctx, userID)
}

func (r *Repository) GetReadingSummary(ctx context.Context, userID int64) (*reading.ReadingSummary, error) {
	streak, err := r.GetUserStreak(ctx, userID)
	if err != nil {
		return nil, err
	}

	todayReadCount, err := r.GetTodayReadCount(ctx, userID)
	if err != nil {
		return nil, err
	}

	todayPagesRead, err := r.GetTodayPagesRead(ctx, userID)
	if err != nil {
		return nil, err
	}

	weeklyPagesRead, err := r.GetWeeklyPagesRead(ctx, userID)
	if err != nil {
		return nil, err
	}

	return &reading.ReadingSummary{
		CurrentStreak:   streak,
		TodayReadCount:  todayReadCount,
		TodayPagesRead:  todayPagesRead,
		WeeklyPagesRead: weeklyPagesRead,
	}, nil
}

func (r *Repository) UsersByCity(ctx context.Context) (map[string][]*model.User, error) {
	query := `
		SELECT id, city, last_page, pages_per_prayer, language, is_active, enabled_prayers_mask, blocked_at
		FROM users
		WHERE blocked_at IS NULL AND city IS NOT NULL AND city != ''
		ORDER BY city`

	rows, err := r.pool.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to query users by city: %w", err)
	}
	defer rows.Close()

	usersByCity := make(map[string][]*model.User)
	for rows.Next() {
		var user model.User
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

func (r *Repository) CreatePrayerTasks(ctx context.Context, tasks []*model.PrayerTask) error {
	if len(tasks) == 0 {
		return nil
	}

	query := `
		INSERT INTO prayer_tasks (user_id, scheduled_time, prayer_name, status, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (user_id, scheduled_time, prayer_name) DO NOTHING`

	batch := &pgx.Batch{}
	for _, task := range tasks {
		batch.Queue(query, task.UserID, task.ScheduledTime, task.PrayerName, task.Status, task.CreatedAt, task.UpdatedAt)
	}

	br := r.pool.SendBatch(ctx, batch)
	defer func() {
		_ = br.Close()
	}()

	for i := 0; i < len(tasks); i++ {
		_, err := br.Exec()
		if err != nil {
			return fmt.Errorf("failed to execute batch insert for task %d: %w", i, err)
		}
	}

	return nil
}

func (r *Repository) GetPendingTasks(ctx context.Context, limit int) ([]*model.PrayerTask, error) {
	query := `
		SELECT id, user_id, scheduled_time, prayer_name, status, created_at, updated_at, attempts, error_message
		FROM prayer_tasks
		WHERE status = $1 AND scheduled_time <= NOW()
		ORDER BY scheduled_time
		LIMIT $2`

	rows, err := r.pool.Query(ctx, query, model.PrayerTaskStatusPending, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to query pending tasks: %w", err)
	}
	defer rows.Close()

	var tasks []*model.PrayerTask
	for rows.Next() {
		var task model.PrayerTask
		if err := rows.Scan(&task.ID, &task.UserID, &task.ScheduledTime, &task.PrayerName, &task.Status, &task.CreatedAt, &task.UpdatedAt, &task.Attempts, &task.ErrorMessage); err != nil {
			return nil, fmt.Errorf("failed to scan task: %w", err)
		}
		tasks = append(tasks, &task)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating task rows: %w", err)
	}

	return tasks, nil
}

func (r *Repository) UpdateTask(ctx context.Context, taskID int64, status model.PrayerTaskStatus, scheduledTime *time.Time, errorMsg *string, attempts int) error {
	query := `
		UPDATE prayer_tasks
		SET status = $1, scheduled_time = COALESCE($2, scheduled_time), error_message = $3, attempts = $4, updated_at = NOW()
		WHERE id = $5`

	result, err := r.pool.Exec(ctx, query, status, scheduledTime, errorMsg, attempts, taskID)
	if err != nil {
		return fmt.Errorf("failed to update task: %w", err)
	}

	if result.RowsAffected() == 0 {
		return fmt.Errorf("task not found")
	}

	return nil
}

func (r *Repository) DeleteCompletedTasks(ctx context.Context, before time.Time) error {
	query := `
		DELETE FROM prayer_tasks
		WHERE status IN ($1, $2, $3) AND updated_at < $4`

	_, err := r.pool.Exec(ctx, query, model.PrayerTaskStatusCompleted, model.PrayerTaskStatusFailed, model.PrayerTaskStatusCancelled, before)
	if err != nil {
		return fmt.Errorf("failed to delete completed tasks: %w", err)
	}

	return nil
}

func (r *Repository) DeleteUserPendingTasks(ctx context.Context, userID int64) error {
	query := `
		DELETE FROM prayer_tasks
		WHERE user_id = $1 AND status = $2 AND scheduled_time > NOW()`

	result, err := r.pool.Exec(ctx, query, userID, model.PrayerTaskStatusPending)
	if err != nil {
		return fmt.Errorf("failed to delete user pending tasks: %w", err)
	}

	rowsAffected := result.RowsAffected()
	if rowsAffected > 0 {
		r.log.Debugf("Deleted %d pending tasks for user %d", rowsAffected, userID)
	}

	return nil
}

func (r *Repository) UpdateUserEnabledPrayers(ctx context.Context, id int64, mask int) error {
	query := `
		UPDATE users
		SET enabled_prayers_mask = $1, updated_at = NOW()
		WHERE id = $2`

	result, err := r.pool.Exec(ctx, query, mask, id)
	if err != nil {
		return fmt.Errorf("failed to update user enabled prayers: %w", err)
	}

	if result.RowsAffected() == 0 {
		return fmt.Errorf("user not found")
	}

	return nil
}

func (r *Repository) CompleteOnboarding(ctx context.Context, id int64, language, city string, lastPage int) error {
	query := `
		UPDATE users
		SET language = $1, city = $2, last_page = $3, is_active = true, enabled_prayers_mask = $5, updated_at = NOW()
		WHERE id = $4`

	result, err := r.pool.Exec(ctx, query, language, city, lastPage, id, model.PrayerMaskMaghrib)
	if err != nil {
		return fmt.Errorf("failed to complete onboarding: %w", err)
	}

	if result.RowsAffected() == 0 {
		return fmt.Errorf("user not found")
	}

	return nil
}

// GetTotalPagesRead возвращает общее количество прочитанных страниц пользователем
func (r *Repository) GetTotalPagesRead(ctx context.Context, userID int64) (int, error) {
	var totalPages int

	query := `SELECT COALESCE(SUM(pages_read), 0) FROM user_confirmed_read WHERE user_id = $1`

	err := r.pool.QueryRow(ctx, query, userID).Scan(&totalPages)
	if err != nil {
		return 0, fmt.Errorf("failed to get total pages read: %w", err)
	}

	return totalPages, nil
}

// RepairableYesterday reports whether the user missed exactly yesterday off a
// streak worth saving and is off cooldown.
func (r *Repository) RepairableYesterday(ctx context.Context, userID int64) (bool, error) {
	return r.readingDay.RepairableYesterday(ctx, userID, reading.MinStreakForRepair, reading.RepairCooldownDays)
}

// RecordStreakRepair marks yesterday as repaid, reporting whether this call is
// the one that did it.
func (r *Repository) RecordStreakRepair(ctx context.Context, userID int64) (bool, error) {
	return r.readingDay.RecordRepair(ctx, userID)
}

// GetKhatmCount returns how many full read-throughs the user has completed.
func (r *Repository) GetKhatmCount(ctx context.Context, userID int64) (int, error) {
	var count int

	query := `SELECT khatm_count FROM users WHERE id = $1`

	err := r.pool.QueryRow(ctx, query, userID).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("failed to get khatm count: %w", err)
	}

	return count, nil
}

// GetUserStreak calculates current reading streak from user_confirmed_read
// Returns streak count (consecutive days reading, including today or yesterday)
func (r *Repository) GetUserStreak(ctx context.Context, userID int64) (int, error) {
	streak, err := r.readingDay.CurrentStreak(ctx, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, nil
		}
		return 0, fmt.Errorf("failed to get user streak: %w", err)
	}
	return streak, nil
}

// GetInactiveUsers returns users who haven't read in the specified number of days
// but are still active (is_active=true, blocked_at IS NULL).
// Users already on the minimum load (≤1 page, at most one prayer enabled) are excluded —
// there's nothing left to soften for them, so the re-engagement offer would be a no-op.
// cooldownDays gates how often the same user can be contacted: users whose last_reengagement_at
// is within the cooldown window are skipped.
func (r *Repository) GetInactiveUsers(ctx context.Context, days, cooldownDays int) ([]*model.User, error) {
	query := `
		SELECT u.id, u.city, u.last_page, u.pages_per_prayer, u.language, u.is_active, u.enabled_prayers_mask, u.blocked_at
		FROM users u
		WHERE u.is_active = TRUE
		  AND u.blocked_at IS NULL
		  AND NOT (u.pages_per_prayer <= 1 AND (u.enabled_prayers_mask & (u.enabled_prayers_mask - 1)) = 0)
		  AND (u.last_reengagement_at IS NULL OR u.last_reengagement_at < NOW() - $2 * INTERVAL '1 day')
		  AND u.id NOT IN (
			SELECT DISTINCT user_id
			FROM user_confirmed_read
			WHERE read_at >= NOW() - $1 * INTERVAL '1 day'
		  )
		  AND u.id IN (
			SELECT DISTINCT user_id FROM user_confirmed_read
		  )`

	rows, err := r.pool.Query(ctx, query, days, cooldownDays)
	if err != nil {
		return nil, fmt.Errorf("failed to query inactive users: %w", err)
	}
	defer rows.Close()

	var users []*model.User
	for rows.Next() {
		var user model.User
		if err := rows.Scan(&user.ID, &user.City, &user.LastPage, &user.PagesPerPrayer, &user.Language, &user.IsActive, &user.EnabledPrayersMask, &user.BlockedAt); err != nil {
			return nil, fmt.Errorf("failed to scan inactive user: %w", err)
		}
		users = append(users, &user)
	}

	return users, nil
}

// MarkReengagementSent stamps the user's last_reengagement_at to NOW() after a successful send.
// The cooldown filter in GetInactiveUsers keeps this user out of the next runs until the window expires.
func (r *Repository) MarkReengagementSent(ctx context.Context, userID int64) error {
	_, err := r.pool.Exec(ctx, `UPDATE users SET last_reengagement_at = NOW() WHERE id = $1`, userID)
	if err != nil {
		return fmt.Errorf("mark reengagement sent: %w", err)
	}
	return nil
}

// GetUserIDsInactive returns IDs of users who are active, not blocked, have read at least once,
// but have not read in the last days days.
func (r *Repository) GetUserIDsInactive(ctx context.Context, days int) ([]int64, error) {
	query := `
		SELECT u.id
		FROM users u
		WHERE u.is_active = TRUE
		  AND u.blocked_at IS NULL
		  AND u.id NOT IN (
			SELECT DISTINCT user_id
			FROM user_confirmed_read
			WHERE read_at >= NOW() - $1 * INTERVAL '1 day'
		  )
		  AND u.id IN (
			SELECT DISTINCT user_id FROM user_confirmed_read
		  )
		ORDER BY u.id`

	rows, err := r.pool.Query(ctx, query, days)
	if err != nil {
		return nil, fmt.Errorf("failed to query inactive user ids: %w", err)
	}
	defer rows.Close()

	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("failed to scan user id: %w", err)
		}
		ids = append(ids, id)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error iterating user rows: %w", err)
	}

	return ids, nil
}

// GetTodayReadCount returns the number of confirmed reads today with pages_read > 0
func (r *Repository) GetTodayReadCount(ctx context.Context, userID int64) (int, error) {
	count, err := r.readingDay.TodayReadCount(ctx, userID)
	if err != nil {
		return 0, fmt.Errorf("failed to get today read count: %w", err)
	}
	return count, nil
}

// GetTodayPagesRead returns total pages read today
func (r *Repository) GetTodayPagesRead(ctx context.Context, userID int64) (int, error) {
	total, err := r.readingDay.TodayPagesRead(ctx, userID)
	if err != nil {
		return 0, fmt.Errorf("failed to get today pages read: %w", err)
	}
	return total, nil
}

// GetWeeklyPagesRead returns total pages read this week (since Monday)
func (r *Repository) GetWeeklyPagesRead(ctx context.Context, userID int64) (int, error) {
	total, err := r.readingDay.WeeklyPagesRead(ctx, userID)
	if err != nil {
		return 0, fmt.Errorf("failed to get weekly pages read: %w", err)
	}
	return total, nil
}

// fileIDColumn names the mushaf_file_ids column for a theme and media kind.
// Photo and document file_ids are different Telegram objects, so each
// (theme, kind) pair has its own column.
func fileIDColumn(dark, photo bool) string {
	switch {
	case photo && dark:
		return "photo_file_id_dark"
	case photo:
		return "photo_file_id"
	case dark:
		return "file_id_dark"
	default:
		return "file_id"
	}
}

// GetFileIDs returns a map of page_number -> file_id for the given page numbers,
// read from the column for the requested theme and kind.
func (r *Repository) GetFileIDs(ctx context.Context, pageNumbers []int, dark, photo bool) (map[int]string, error) {
	if len(pageNumbers) == 0 {
		return make(map[int]string), nil
	}

	col := fileIDColumn(dark, photo)
	query := fmt.Sprintf(`SELECT page_number, %s FROM mushaf_file_ids WHERE page_number = ANY($1) AND %s IS NOT NULL`, col, col)
	rows, err := r.pool.Query(ctx, query, pageNumbers)
	if err != nil {
		return nil, fmt.Errorf("failed to query file IDs: %w", err)
	}
	defer rows.Close()

	result := make(map[int]string, len(pageNumbers))
	for rows.Next() {
		var pageNumber int
		var fileID string
		if err := rows.Scan(&pageNumber, &fileID); err != nil {
			return nil, fmt.Errorf("failed to scan file ID row: %w", err)
		}
		// A stored value Telegram will reject is worse than no value at all: it
		// fails the send instead of falling through to the miss path. Drop it
		// here so every reader — the sender and seed-mushaf's skip check alike —
		// treats it as uncached and re-seeds it.
		if !mushafmedia.ValidFileID(fileID) {
			r.log.Warnf("GetFileIDs: ignoring implausible %s for page %d; re-run `main seed-mushaf`", col, pageNumber)
			continue
		}
		result[pageNumber] = fileID
	}

	return result, rows.Err()
}

// SaveFileID upserts one page's file_id into the column for its theme and kind.
func (r *Repository) SaveFileID(ctx context.Context, pageNumber int, fileID string, dark, photo bool) error {
	col := fileIDColumn(dark, photo)
	// Refuse to store what Telegram will reject. A bad row here is not a bad
	// row later — it is a page that stops being deliverable until someone reads
	// the send error and traces it back to this table.
	if !mushafmedia.ValidFileID(fileID) {
		return fmt.Errorf("refusing to cache implausible %s for page %d", col, pageNumber)
	}

	query := fmt.Sprintf(`
		INSERT INTO mushaf_file_ids (page_number, %s)
		VALUES ($1, $2)
		ON CONFLICT (page_number) DO UPDATE SET %s = EXCLUDED.%s`, col, col, col)

	_, err := r.pool.Exec(ctx, query, pageNumber, fileID)
	if err != nil {
		return fmt.Errorf("failed to save file ID for page %d: %w", pageNumber, err)
	}

	return nil
}

// ResetUserSettings resets user to gentle settings (1 page, 3 prayers)
func (r *Repository) ResetUserSettings(ctx context.Context, userID int64, pagesPerPrayer int, prayersMask int) error {
	query := `
		UPDATE users
		SET pages_per_prayer = $1, enabled_prayers_mask = $2, updated_at = NOW()
		WHERE id = $3`

	_, err := r.pool.Exec(ctx, query, pagesPerPrayer, prayersMask, userID)
	if err != nil {
		return fmt.Errorf("failed to reset user settings: %w", err)
	}

	return nil
}
