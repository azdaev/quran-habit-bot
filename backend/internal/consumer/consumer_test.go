package consumer

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/azdaev/quran-habit-bot/backend/internal/models"
	"github.com/azdaev/quran-habit-bot/backend/internal/prayercache"
	"github.com/azdaev/quran-habit-bot/backend/internal/services"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

// --- mocks ---

type mockNotifier struct {
	notifyErr      error
	onNotify       func()
	broadcastErr   error
	notifyCalls    []notifyCall
	broadcastCalls []broadcastCall
}

type notifyCall struct {
	userID     int64
	prayerName string
}

type broadcastCall struct {
	userID int64
	text   string
}

func (m *mockNotifier) SendPrayerNotification(userID int64, prayerName string) error {
	m.notifyCalls = append(m.notifyCalls, notifyCall{userID, prayerName})
	if m.onNotify != nil {
		m.onNotify()
	}
	return m.notifyErr
}

func (m *mockNotifier) SendBroadcast(userID int64, text string) error {
	m.broadcastCalls = append(m.broadcastCalls, broadcastCall{userID, text})
	return m.broadcastErr
}

// errGeocoder always errors so scheduleNextPrayer bails out gracefully.
type errGeocoder struct{}

func (e *errGeocoder) GetCoordinates(_ context.Context, _ string) (*services.Coordinates, error) {
	return nil, fmt.Errorf("stub: geocoding not wired in tests")
}

// errCache always errors.
type errCache struct{}

func (e *errCache) GetPrayerTime(_ context.Context, _, _ float64, _, _ string) (time.Time, error) {
	return time.Time{}, fmt.Errorf("stub: prayer cache not wired in tests")
}
func (e *errCache) GetDayPrayers(_ context.Context, _, _ float64, _ string, _ bool) (map[string]time.Time, error) {
	return nil, fmt.Errorf("stub: prayer cache not wired in tests")
}
func (e *errCache) CurrentPrayerAt(_ context.Context, _, _ float64, _ time.Time) (string, error) {
	return "", fmt.Errorf("stub: prayer cache not wired in tests")
}
func (e *errCache) PrefetchNextMonthIfNeeded(_ context.Context, _, _ float64) {}

var (
	_ services.Geocoder = (*errGeocoder)(nil)
	_ prayercache.Cache = (*errCache)(nil)
	_ BotNotifier       = (*mockNotifier)(nil)
)

func testLogger() *logrus.Logger {
	log := logrus.New()
	log.SetLevel(logrus.ErrorLevel)
	return log
}

func testConsumer(pool *pgxpool.Pool, notifier BotNotifier) *Consumer {
	return newConsumerForTest(pool, notifier, &errCache{}, &errGeocoder{}, testLogger())
}

// --- DB setup ---

const consumerSchema = `
CREATE TABLE IF NOT EXISTS users (
    id                   BIGINT PRIMARY KEY,
    city                 VARCHAR,
    last_page            INT     NOT NULL DEFAULT 1,
    pages_per_prayer     INT     NOT NULL DEFAULT 1,
    language             VARCHAR NOT NULL DEFAULT 'ru',
    is_active            BOOLEAN NOT NULL DEFAULT true,
    enabled_prayers_mask INT     NOT NULL DEFAULT 8,
    blocked_at           TIMESTAMP,
    theme                VARCHAR NOT NULL DEFAULT 'auto',
    created_at           TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at           TIMESTAMP NOT NULL DEFAULT NOW(),
    last_reengagement_at TIMESTAMP
);
CREATE TABLE IF NOT EXISTS prayer_tasks (
    id             BIGSERIAL PRIMARY KEY,
    user_id        BIGINT    NOT NULL,
    scheduled_time TIMESTAMP NOT NULL,
    prayer_name    VARCHAR   NOT NULL,
    status         VARCHAR   NOT NULL DEFAULT 'pending',
    created_at     TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at     TIMESTAMP NOT NULL DEFAULT NOW(),
    attempts       INT       NOT NULL DEFAULT 0,
    error_message  TEXT,
    CONSTRAINT unique_user_prayer_time UNIQUE (user_id, scheduled_time, prayer_name)
);
CREATE TABLE IF NOT EXISTS broadcast_tasks (
    id            BIGSERIAL PRIMARY KEY,
    user_id       BIGINT    NOT NULL,
    message_text  TEXT      NOT NULL,
    status        VARCHAR   NOT NULL DEFAULT 'pending',
    created_at    TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at    TIMESTAMP NOT NULL DEFAULT NOW(),
    attempts      INT       NOT NULL DEFAULT 0,
    error_message TEXT
);
`

func newTestDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()

	pgc, err := postgres.Run(ctx, "postgres:15-alpine",
		postgres.WithDatabase("consumer_test"),
		postgres.WithUsername("postgres"),
		postgres.WithPassword("postgres"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).
				WithStartupTimeout(60*time.Second),
		),
	)
	require.NoError(t, err, "start postgres container")
	t.Cleanup(func() { _ = pgc.Terminate(context.Background()) })

	dsn, err := pgc.ConnectionString(ctx, "sslmode=disable")
	require.NoError(t, err)

	pool, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	_, err = pool.Exec(ctx, consumerSchema)
	require.NoError(t, err, "create schema")

	return pool
}

//  func resetTables(t *testing.T, pool *pgxpool.Pool) {
//	t.Helper()
//	_, err := pool.Exec(context.Background(),
//		`TRUNCATE users, prayer_tasks, broadcast_tasks RESTART IDENTITY CASCADE`)
//	require.NoError(t, err)
//  }

func seedUser(t *testing.T, pool *pgxpool.Pool, userID int64) {
	t.Helper()
	_, err := pool.Exec(context.Background(), `
		INSERT INTO users (id, city, last_page, pages_per_prayer, language, is_active, enabled_prayers_mask)
		VALUES ($1, 'london', 1, 1, 'en', true, 8)
		ON CONFLICT (id) DO NOTHING`, userID)
	require.NoError(t, err)
}

func insertPrayerTask(t *testing.T, pool *pgxpool.Pool, userID int64, attempts int, scheduledAt time.Time) int64 {
	t.Helper()
	var id int64
	err := pool.QueryRow(context.Background(), `
		INSERT INTO prayer_tasks (user_id, prayer_name, scheduled_time, status, attempts, created_at, updated_at)
		VALUES ($1, 'maghrib', $2, 'pending', $3, NOW(), NOW())
		RETURNING id`,
		userID, scheduledAt, attempts,
	).Scan(&id)
	require.NoError(t, err)
	return id
}

func taskStatus(t *testing.T, pool *pgxpool.Pool, id int64) string {
	t.Helper()
	var status string
	err := pool.QueryRow(context.Background(),
		`SELECT status FROM prayer_tasks WHERE id = $1`, id).Scan(&status)
	require.NoError(t, err)
	return status
}

// --- processTask tests ---

func TestProcessTask_UserBlockedDuringDeliveryCancelled(t *testing.T) {
	pool := newTestDB(t)
	ctx := context.Background()
	seedUser(t, pool, 9100)
	taskID := insertPrayerTask(t, pool, 9100, 0, time.Now().UTC().Add(-time.Minute))
	notifier := &mockNotifier{onNotify: func() {
		_, err := pool.Exec(ctx, "UPDATE users SET blocked_at = NOW() WHERE id = 9100")
		require.NoError(t, err)
	}}
	c := testConsumer(pool, notifier)
	task := &models.PrayerTask{ID: taskID, UserID: 9100, PrayerName: models.PrayerMaghrib, Status: models.PrayerTaskStatusPending}
	require.NoError(t, c.processTask(ctx, task))
	require.Equal(t, "cancelled", taskStatus(t, pool, taskID))
	require.Len(t, notifier.notifyCalls, 1)
	var count int
	require.NoError(t, pool.QueryRow(ctx, "SELECT count(*) FROM prayer_tasks WHERE user_id = 9100").Scan(&count))
	require.Equal(t, 1, count, "a skipped notification must not continue the rolling chain")
}

func TestProcessTask_IneligibleUserCancelled(t *testing.T) {
	pool := newTestDB(t)
	for i, state := range []string{"blocked_at = NOW()", "is_active = false", "enabled_prayers_mask = 0"} {
		t.Run(state, func(t *testing.T) {
			userID := int64(9100 + i)
			seedUser(t, pool, userID)
			_, err := pool.Exec(context.Background(), "UPDATE users SET "+state+" WHERE id = $1", userID)
			require.NoError(t, err)
			taskID := insertPrayerTask(t, pool, userID, 0, time.Now().UTC().Add(-time.Minute))
			notifier := &mockNotifier{}
			c := testConsumer(pool, notifier)
			task := &models.PrayerTask{ID: taskID, UserID: userID, PrayerName: models.PrayerMaghrib, Status: models.PrayerTaskStatusPending}
			require.NoError(t, c.processTask(context.Background(), task))
			require.Equal(t, string(models.PrayerTaskStatusCancelled), taskStatus(t, pool, taskID))
			require.Empty(t, notifier.notifyCalls)
		})
	}
}

func TestProcessTasks_CancelsFutureTasksForBlockedUsers(t *testing.T) {
	pool := newTestDB(t)
	seedUser(t, pool, 9100)
	_, err := pool.Exec(context.Background(), "UPDATE users SET blocked_at = NOW() WHERE id = 9100")
	require.NoError(t, err)
	taskID := insertPrayerTask(t, pool, 9100, 0, time.Now().UTC().Add(24*time.Hour))
	c := testConsumer(pool, &mockNotifier{})
	require.NoError(t, c.processTasks(context.Background()))
	require.Equal(t, string(models.PrayerTaskStatusCancelled), taskStatus(t, pool, taskID))
}

func TestProcessTask_SuccessMarksCompleted(t *testing.T) {
	pool := newTestDB(t)
	seedUser(t, pool, 9001)
	taskID := insertPrayerTask(t, pool, 9001, 0, time.Now().Add(-time.Minute))

	notifier := &mockNotifier{}
	c := testConsumer(pool, notifier)

	task := &models.PrayerTask{
		ID: taskID, UserID: 9001, PrayerName: models.PrayerMaghrib,
		Status: models.PrayerTaskStatusPending, Attempts: 0,
	}
	require.NoError(t, c.processTask(context.Background(), task))

	assert.Equal(t, string(models.PrayerTaskStatusCompleted), taskStatus(t, pool, taskID))
	require.Len(t, notifier.notifyCalls, 1)
	assert.Equal(t, int64(9001), notifier.notifyCalls[0].userID)
	assert.Equal(t, "maghrib", notifier.notifyCalls[0].prayerName)
}

func TestProcessTask_FirstFailureSchedulesRetry(t *testing.T) {
	pool := newTestDB(t)
	seedUser(t, pool, 9001)
	taskID := insertPrayerTask(t, pool, 9001, 0, time.Now().Add(-time.Minute))

	notifier := &mockNotifier{notifyErr: fmt.Errorf("telegram unavailable")}
	c := testConsumer(pool, notifier)

	task := &models.PrayerTask{
		ID: taskID, UserID: 9001, PrayerName: models.PrayerMaghrib,
		Status: models.PrayerTaskStatusPending, Attempts: 0,
	}
	assert.Error(t, c.processTask(context.Background(), task))

	var status string
	var attempts int
	require.NoError(t, pool.QueryRow(context.Background(),
		`SELECT status, attempts FROM prayer_tasks WHERE id = $1`, taskID).Scan(&status, &attempts))
	assert.Equal(t, string(models.PrayerTaskStatusPending), status, "should stay pending for retry")
	assert.Equal(t, 1, attempts)
}

func TestProcessTask_MaxRetriesMarksFailed(t *testing.T) {
	pool := newTestDB(t)
	seedUser(t, pool, 9001)
	taskID := insertPrayerTask(t, pool, 9001, MaxRetries-1, time.Now().Add(-time.Minute))

	notifier := &mockNotifier{notifyErr: fmt.Errorf("still broken")}
	c := testConsumer(pool, notifier)

	task := &models.PrayerTask{
		ID: taskID, UserID: 9001, PrayerName: models.PrayerMaghrib,
		Status: models.PrayerTaskStatusPending, Attempts: MaxRetries - 1,
	}
	assert.Error(t, c.processTask(context.Background(), task))
	assert.Equal(t, string(models.PrayerTaskStatusFailed), taskStatus(t, pool, taskID))
}

// TestProcessTasks_StaleTasksCancelledNotSent: after downtime (deploy, crash)
// the queue holds reminders whose prayer happened hours ago. Sending them all
// at once on restart means e.g. a fajr reminder arriving at 20:00. Tasks past
// the staleness cutoff must be cancelled, not delivered; fresh ones still go.
func TestProcessTasks_StaleTasksCancelledNotSent(t *testing.T) {
	pool := newTestDB(t)
	seedUser(t, pool, 9001)

	// UTC explicitly: prod always stores UTC instants in the TIMESTAMP column.
	staleID := insertPrayerTask(t, pool, 9001, 0, time.Now().UTC().Add(-StaleTaskCutoff-time.Hour))
	freshID := insertPrayerTask(t, pool, 9001, 0, time.Now().UTC().Add(-5*time.Minute))

	notifier := &mockNotifier{}
	c := testConsumer(pool, notifier)

	require.NoError(t, c.processTasks(context.Background()))

	assert.Equal(t, string(models.PrayerTaskStatusCancelled), taskStatus(t, pool, staleID),
		"stale task must be cancelled, not sent hours late")
	assert.Equal(t, string(models.PrayerTaskStatusCompleted), taskStatus(t, pool, freshID),
		"fresh task must still be delivered")
	require.Len(t, notifier.notifyCalls, 1, "only the fresh task may produce a notification")
	assert.Equal(t, int64(9001), notifier.notifyCalls[0].userID)
}

// --- scheduleNextPrayer tests ---

type stubGeocoder struct{ lat, lng float64 }

func (s *stubGeocoder) GetCoordinates(_ context.Context, _ string) (*services.Coordinates, error) {
	return &services.Coordinates{Lat: s.lat, Lng: s.lng}, nil
}

// dateCache serves GetPrayerTime from a fixed date->prayer->time map,
// mirroring the real cache's local-date keying.
type dateCache struct {
	days map[string]map[string]time.Time
}

func (d *dateCache) GetPrayerTime(_ context.Context, _, _ float64, date, prayerName string) (time.Time, error) {
	day, ok := d.days[date]
	if !ok {
		return time.Time{}, fmt.Errorf("no data for date %s", date)
	}
	t, ok := day[prayerName]
	if !ok {
		return time.Time{}, fmt.Errorf("prayer %q not found for %s", prayerName, date)
	}
	return t, nil
}
func (d *dateCache) GetDayPrayers(_ context.Context, _, _ float64, _ string, _ bool) (map[string]time.Time, error) {
	return nil, fmt.Errorf("not implemented")
}
func (d *dateCache) CurrentPrayerAt(_ context.Context, _, _ float64, _ time.Time) (string, error) {
	return "", fmt.Errorf("not implemented")
}
func (d *dateCache) PrefetchNextMonthIfNeeded(_ context.Context, _, _ float64) {}

var (
	_ prayercache.Cache = (*dateCache)(nil)
	_ services.Geocoder = (*stubGeocoder)(nil)
)

// TestScheduleNextPrayer_EastOfUTCFajr reproduces the rolling-scheduling half of
// the summer-Fajr bug: for cities east of UTC, "tomorrow's" local-date Fajr entry
// resolves to the very UTC instant that was just sent (Kazan Fajr 01:30 local =
// 22:30 UTC the previous day), so the insert hits ON CONFLICT with the completed
// row and the chain silently dies. The scheduler must search forward for the
// first occurrence strictly in the future.
func TestScheduleNextPrayer_EastOfUTCFajr(t *testing.T) {
	pool := newTestDB(t)
	seedUser(t, pool, 9001)
	// This user has Fajr enabled — the rolling chain must continue for it.
	_, err := pool.Exec(context.Background(),
		`UPDATE users SET enabled_prayers_mask = $1 WHERE id = 9001`, models.PrayerMaskAll)
	require.NoError(t, err)

	now := time.Now().UTC().Truncate(time.Second)
	today := now.Format("2006-01-02")
	tomorrow := now.AddDate(0, 0, 1).Format("2006-01-02")
	dayAfter := now.AddDate(0, 0, 2).Format("2006-01-02")
	nextFajr := now.Add(24*time.Hour - time.Minute)

	// The just-completed fajr task: scheduled (and sent) right now.
	var taskID int64
	require.NoError(t, pool.QueryRow(context.Background(), `
		INSERT INTO prayer_tasks (user_id, prayer_name, scheduled_time, status, attempts, created_at, updated_at)
		VALUES (9001, 'fajr', $1, 'completed', 1, NOW(), NOW())
		RETURNING id`, now,
	).Scan(&taskID))

	cache := &dateCache{days: map[string]map[string]time.Time{
		today:    {"fajr": now.Add(-24 * time.Hour)}, // today's local-date fajr: already sent yesterday evening UTC
		tomorrow: {"fajr": now},                      // tomorrow's local-date fajr: the instant just sent
		dayAfter: {"fajr": nextFajr},                 // the actual next occurrence
	}}

	c := newConsumerForTest(pool, &mockNotifier{}, cache, &stubGeocoder{lat: 55.79, lng: 49.11}, testLogger())

	task := &models.PrayerTask{
		ID: taskID, UserID: 9001, PrayerName: models.PrayerFajr,
		ScheduledTime: now, Status: models.PrayerTaskStatusCompleted, Attempts: 1,
	}
	c.scheduleNextPrayer(context.Background(), task)

	var cnt int
	var scheduled time.Time
	err = pool.QueryRow(context.Background(), `
		SELECT COUNT(*), COALESCE(MAX(scheduled_time), 'epoch'::timestamp)
		FROM prayer_tasks WHERE user_id = 9001 AND prayer_name = 'fajr' AND status = 'pending'`,
	).Scan(&cnt, &scheduled)
	require.NoError(t, err)

	require.Equal(t, 1, cnt, "a pending fajr task for the NEXT occurrence must exist (chain must not die)")
	assert.Equal(t, nextFajr, scheduled.UTC(), "next task must be the first occurrence strictly in the future")
}

// --- processBroadcastTask tests ---

func TestProcessBroadcastTask_SuccessMarksCompleted(t *testing.T) {
	pool := newTestDB(t)
	seedUser(t, pool, 9001)

	var taskID int64
	require.NoError(t, pool.QueryRow(context.Background(), `
		INSERT INTO broadcast_tasks (user_id, message_text, status, attempts, created_at, updated_at)
		VALUES (9001, 'hello', 'pending', 0, NOW(), NOW()) RETURNING id`,
	).Scan(&taskID))

	notifier := &mockNotifier{}
	c := testConsumer(pool, notifier)

	bTask := &models.BroadcastTask{
		ID: taskID, UserID: 9001, MessageText: "hello",
		Status: models.BroadcastTaskStatusPending, Attempts: 0,
	}
	require.NoError(t, c.processBroadcastTask(context.Background(), bTask))

	var status string
	require.NoError(t, pool.QueryRow(context.Background(),
		`SELECT status FROM broadcast_tasks WHERE id = $1`, taskID).Scan(&status))
	assert.Equal(t, string(models.BroadcastTaskStatusCompleted), status)
	require.Len(t, notifier.broadcastCalls, 1)
	assert.Equal(t, "hello", notifier.broadcastCalls[0].text)
}

func TestProcessBroadcastTask_MaxRetriesMarksFailed(t *testing.T) {
	pool := newTestDB(t)
	seedUser(t, pool, 9001)

	var taskID int64
	require.NoError(t, pool.QueryRow(context.Background(), `
		INSERT INTO broadcast_tasks (user_id, message_text, status, attempts, created_at, updated_at)
		VALUES (9001, 'hello', 'pending', $1, NOW(), NOW()) RETURNING id`, MaxRetries-1,
	).Scan(&taskID))

	notifier := &mockNotifier{broadcastErr: fmt.Errorf("delivery failed")}
	c := testConsumer(pool, notifier)

	bTask := &models.BroadcastTask{
		ID: taskID, UserID: 9001, MessageText: "hello",
		Status: models.BroadcastTaskStatusPending, Attempts: MaxRetries - 1,
	}
	assert.Error(t, c.processBroadcastTask(context.Background(), bTask))

	var status string
	require.NoError(t, pool.QueryRow(context.Background(),
		`SELECT status FROM broadcast_tasks WHERE id = $1`, taskID).Scan(&status))
	assert.Equal(t, string(models.BroadcastTaskStatusFailed), status)
}
