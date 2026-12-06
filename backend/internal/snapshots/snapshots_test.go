package snapshots

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

func TestLatestDueDate_RespectsThreeAMUTC(t *testing.T) {
	for _, test := range []struct{ now, expected string }{
		{"2026-10-02T02:59:59Z", "2026-09-30"},
		{"2026-10-02T03:00:00Z", "2026-10-01"},
		{"2026-10-02T04:48:00Z", "2026-10-01"},
		{"2026-10-02T04:00:00+03:00", "2026-09-30"},
	} {
		now, err := time.Parse(time.RFC3339, test.now)
		require.NoError(t, err)
		require.Equal(t, test.expected, latestDueDate(now))
	}
}

func TestMissingSnapshot_UnknownBlocksAndExistingSnapshotPreserved(t *testing.T) {
	ctx := context.Background()
	pgc, err := postgres.Run(ctx, "postgres:18-alpine",
		postgres.WithDatabase("snapshots_test"), postgres.WithUsername("postgres"), postgres.WithPassword("postgres"),
		testcontainers.WithWaitStrategy(wait.ForLog("database system is ready to accept connections").WithOccurrence(2).WithStartupTimeout(time.Minute)))
	require.NoError(t, err)
	t.Cleanup(func() { _ = pgc.Terminate(context.Background()) })
	dsn, err := pgc.ConnectionString(ctx, "sslmode=disable")
	require.NoError(t, err)
	db, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	t.Cleanup(db.Close)
	_, err = db.Exec(ctx, `
		CREATE TABLE users (id bigint PRIMARY KEY, city text);
		CREATE TABLE cities (name_normalized text PRIMARY KEY, tz text);
		CREATE TABLE user_confirmed_read (user_id bigint, read_at timestamptz, pages_read int);
		CREATE TABLE streak_repairs (user_id bigint, repaired_date date);
		CREATE TABLE daily_snapshots (snapshot_date date PRIMARY KEY, blocked_users int, streak_7plus int);
		INSERT INTO users VALUES (1, 'london');
		INSERT INTO cities VALUES ('london', 'UTC');
		INSERT INTO user_confirmed_read SELECT 1, d, 1 FROM generate_series('2026-09-25'::timestamptz, '2026-10-01'::timestamptz, interval '1 day') d;
		INSERT INTO daily_snapshots VALUES ('2026-09-30', 123, 456);`)
	require.NoError(t, err)
	r := NewRecorder(db, logrus.New())
	now := time.Date(2026, 10, 2, 4, 48, 0, 0, time.UTC)
	require.NoError(t, r.recordMissingSnapshot(ctx, now))
	var blocked *int
	var streak int
	require.NoError(t, db.QueryRow(ctx, `SELECT blocked_users, streak_7plus FROM daily_snapshots WHERE snapshot_date='2026-10-01'`).Scan(&blocked, &streak))
	require.Nil(t, blocked, "a missed point-in-time metric cannot be reconstructed")
	require.Equal(t, 1, streak)
	_, err = db.Exec(ctx, `UPDATE daily_snapshots SET blocked_users=12, streak_7plus=34 WHERE snapshot_date='2026-10-01'`)
	require.NoError(t, err)
	require.NoError(t, r.recordMissingSnapshot(ctx, now))
	require.NoError(t, db.QueryRow(ctx, `SELECT blocked_users, streak_7plus FROM daily_snapshots WHERE snapshot_date='2026-10-01'`).Scan(&blocked, &streak))
	require.Equal(t, 12, *blocked)
	require.Equal(t, 34, streak)
}
