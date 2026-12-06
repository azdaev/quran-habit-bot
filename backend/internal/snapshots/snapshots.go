package snapshots

import (
	"context"
	"fmt"
	"time"

	"github.com/azdaev/quran-habit-bot/readingday"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/sirupsen/logrus"
)

type Recorder struct {
	db         *pgxpool.Pool
	log        *logrus.Logger
	readingDay *readingday.Store
}

func NewRecorder(db *pgxpool.Pool, log *logrus.Logger) *Recorder {
	return &Recorder{db: db, log: log, readingDay: readingday.New(db)}
}

// Start runs the snapshot recorder daily at 03:00 UTC.
func (r *Recorder) Start(ctx context.Context) {
	if err := r.recordMissingSnapshot(ctx, time.Now().UTC()); err != nil {
		r.log.Errorf("Failed to catch up daily snapshot: %v", err)
	}
	for {
		now := time.Now().UTC()
		next := time.Date(now.Year(), now.Month(), now.Day(), 3, 0, 0, 0, time.UTC)
		if !next.After(now) {
			next = next.Add(24 * time.Hour)
		}

		r.log.Infof("Next snapshot scheduled at %s (in %s)", next.Format(time.RFC3339), time.Until(next).Round(time.Second))

		timer := time.NewTimer(time.Until(next))
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
		timer.Stop()

		if err := r.RecordSnapshot(ctx); err != nil {
			r.log.Errorf("Failed to record daily snapshot: %v", err)
		}
	}
}

// Catch up the most recent due day after a restart. The historical block
// count is unknown: NULL preserves that fact instead of inventing a snapshot.
func (r *Recorder) recordMissingSnapshot(ctx context.Context, now time.Time) error {
	date := latestDueDate(now)
	var exists bool
	if err := r.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM daily_snapshots WHERE snapshot_date = $1)`, date).Scan(&exists); err != nil {
		return fmt.Errorf("check due snapshot: %w", err)
	}
	if exists {
		return nil
	}
	streak, err := r.countStreakUsers(ctx, date, 7)
	if err != nil {
		return err
	}
	_, err = r.db.Exec(ctx, `INSERT INTO daily_snapshots (snapshot_date, blocked_users, streak_7plus)
		VALUES ($1, NULL, $2) ON CONFLICT (snapshot_date) DO NOTHING`, date, streak)
	if err != nil {
		return fmt.Errorf("catch up snapshot: %w", err)
	}
	r.log.Warnf("Late snapshot recorded for %s: streak_7plus=%d, historical blocked_users unknown", date, streak)
	return nil
}

func latestDueDate(now time.Time) string {
	now = now.UTC()
	daysAgo := 1
	if now.Hour() < 3 {
		daysAgo = 2
	}
	return now.AddDate(0, 0, -daysAgo).Format("2006-01-02")
}

// RecordSnapshot computes and stores metrics for yesterday.
func (r *Recorder) RecordSnapshot(ctx context.Context) error {
	yesterday := time.Now().UTC().Add(-24 * time.Hour).Format("2006-01-02")
	r.log.Infof("Recording snapshot for %s", yesterday)

	blockedUsers, err := r.countBlockedUsers(ctx)
	if err != nil {
		return fmt.Errorf("count blocked users: %w", err)
	}

	streak7plus, err := r.countStreakUsers(ctx, yesterday, 7)
	if err != nil {
		return fmt.Errorf("count streak users: %w", err)
	}

	err = r.upsertSnapshot(ctx, yesterday, blockedUsers, streak7plus)
	if err != nil {
		return fmt.Errorf("upsert snapshot: %w", err)
	}

	r.log.Infof("Snapshot recorded for %s: blocked=%d, streak_7plus=%d", yesterday, blockedUsers, streak7plus)
	return nil
}

func (r *Recorder) countBlockedUsers(ctx context.Context) (int, error) {
	var count int
	err := r.db.QueryRow(ctx, `SELECT COUNT(*) FROM users WHERE blocked_at IS NOT NULL`).Scan(&count)
	return count, err
}

func (r *Recorder) countStreakUsers(ctx context.Context, asOfDate string, minStreak int) (int, error) {
	return r.readingDay.CountStreakUsers(ctx, asOfDate, minStreak)
}

func (r *Recorder) upsertSnapshot(ctx context.Context, date string, blockedUsers, streak7plus int) error {
	query := `
		INSERT INTO daily_snapshots (snapshot_date, blocked_users, streak_7plus)
		VALUES ($1, $2, $3)
		ON CONFLICT (snapshot_date) DO UPDATE SET
			blocked_users = EXCLUDED.blocked_users,
			streak_7plus = EXCLUDED.streak_7plus`

	_, err := r.db.Exec(ctx, query, date, blockedUsers, streak7plus)
	return err
}
