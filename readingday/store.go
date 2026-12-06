package readingday

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// Queryer is the small seam the reading-day module needs from Postgres.
type Queryer interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Store owns local-day reading facts: streaks, today/week totals, activity
// buckets, and snapshot streak counts.
type Store struct {
	db Queryer
}

func New(db Queryer) *Store {
	return &Store{db: db}
}

const (
	// DefaultMinStreakForRepair is the streak a user must have had before the
	// missed day for a repair to be offered. Below this the habit has not formed
	// yet and offering a way out teaches skipping.
	DefaultMinStreakForRepair = 3
	// DefaultRepairCooldownDays keeps a rescue from becoming a routine.
	DefaultRepairCooldownDays = 7
)

// Day is one local calendar day of reading, as the week strip shows it.
// Repaired days carry no pages but still count towards the streak.
type Day struct {
	Date     time.Time
	Pages    int
	Repaired bool
}

const userTimezoneCTE = `
		WITH tz AS (
			SELECT COALESCE(c.tz, 'UTC') AS zone
			FROM users u
			LEFT JOIN cities c ON c.name_normalized = LOWER(TRIM(u.city))
			WHERE u.id = $1
		)
	`

func normalizeDate(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// ReadingActivity returns the last 60 days of pages read, bucketed by the
// user's local day. The heatmap renders only the most recent 30; the extra 30
// let the stats card compute period-over-period deltas from the same buckets,
// so the delta uses identical local-day accounting to the current total.
func (s *Store) ReadingActivity(ctx context.Context, userID int64) (map[time.Time]int, error) {
	query := userTimezoneCTE + `
		SELECT (read_at AT TIME ZONE (SELECT zone FROM tz))::date as read_date,
		       COALESCE(SUM(pages_read), 0) as pages_count
		FROM user_confirmed_read
		WHERE user_id = $1 AND read_at >= NOW() - INTERVAL '60 days'
		GROUP BY (read_at AT TIME ZONE (SELECT zone FROM tz))::date
		ORDER BY read_date`

	rows, err := s.db.Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("query reading activity: %w", err)
	}
	defer rows.Close()

	activityData := make(map[time.Time]int)
	for rows.Next() {
		var date time.Time
		var count int
		if err := rows.Scan(&date, &count); err != nil {
			return nil, fmt.Errorf("scan activity row: %w", err)
		}
		activityData[normalizeDate(date)] = count
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate activity rows: %w", err)
	}

	return activityData, nil
}

// LastWeek returns the seven local days ending today, oldest first. Days with
// no activity are still returned, so callers can render a fixed-width strip
// without reconstructing the calendar themselves.
func (s *Store) LastWeek(ctx context.Context, userID int64) ([]Day, error) {
	query := userTimezoneCTE + `
		, today AS (
			SELECT (NOW() AT TIME ZONE (SELECT zone FROM tz))::date AS d
		),
		week AS (
			SELECT generate_series((SELECT d FROM today) - 6, (SELECT d FROM today), INTERVAL '1 day')::date AS day
		),
		reads AS (
			SELECT (read_at AT TIME ZONE (SELECT zone FROM tz))::date AS read_date,
			       COALESCE(SUM(pages_read), 0) AS pages
			FROM user_confirmed_read
			WHERE user_id = $1 AND read_at >= NOW() - INTERVAL '10 days'
			GROUP BY 1
		)
		SELECT w.day,
		       COALESCE(r.pages, 0),
		       EXISTS (SELECT 1 FROM streak_repairs sr WHERE sr.user_id = $1 AND sr.repaired_date = w.day)
		FROM week w
		LEFT JOIN reads r ON r.read_date = w.day
		ORDER BY w.day`

	rows, err := s.db.Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("query last week: %w", err)
	}
	defer rows.Close()

	week := make([]Day, 0, 7)
	for rows.Next() {
		var d Day
		if err := rows.Scan(&d.Date, &d.Pages, &d.Repaired); err != nil {
			return nil, fmt.Errorf("scan week row: %w", err)
		}
		d.Date = normalizeDate(d.Date)
		week = append(week, d)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate week rows: %w", err)
	}

	return week, nil
}

// CurrentStreak returns the user's current consecutive-day streak using local
// day buckets derived from the user's city timezone.
func (s *Store) CurrentStreak(ctx context.Context, userID int64) (int, error) {
	query := userTimezoneCTE + `
		, today AS (
			SELECT (NOW() AT TIME ZONE (SELECT zone FROM tz))::date AS d
		),
		reading_dates AS (
			SELECT DISTINCT (read_at AT TIME ZONE (SELECT zone FROM tz))::date AS read_date
			FROM user_confirmed_read
			WHERE user_id = $1 AND pages_read > 0
			UNION
			SELECT repaired_date FROM streak_repairs WHERE user_id = $1
		),
		streak_calc AS (
			SELECT
				read_date,
				read_date - (ROW_NUMBER() OVER (ORDER BY read_date))::int AS streak_group
			FROM reading_dates
			WHERE read_date >= (SELECT d FROM today) - 365
		)
		SELECT COUNT(*) as streak
		FROM streak_calc
		WHERE streak_group = (
			SELECT streak_group
			FROM streak_calc
			WHERE read_date IN ((SELECT d FROM today), (SELECT d FROM today) - 1)
			LIMIT 1
		)`

	var streak int
	err := s.db.QueryRow(ctx, query, userID).Scan(&streak)
	if err != nil {
		return 0, fmt.Errorf("query current streak: %w", err)
	}
	return streak, nil
}

// LongestStreak returns the longest local-day streak for a user.
func (s *Store) LongestStreak(ctx context.Context, userID int64) (int, error) {
	query := userTimezoneCTE + `
		, reading_dates AS (
			SELECT DISTINCT (read_at AT TIME ZONE (SELECT zone FROM tz))::date as read_date
			FROM user_confirmed_read
			WHERE user_id = $1 AND pages_read > 0
			UNION
			SELECT repaired_date FROM streak_repairs WHERE user_id = $1
		),
		streak_groups AS (
			SELECT
				read_date,
				read_date - (ROW_NUMBER() OVER (ORDER BY read_date))::int AS streak_group
			FROM reading_dates
		),
		streak_lengths AS (
			SELECT
				streak_group,
				COUNT(*) as streak_length
			FROM streak_groups
			GROUP BY streak_group
		)
		SELECT COALESCE(MAX(streak_length), 0)
		FROM streak_lengths`

	var longest int
	err := s.db.QueryRow(ctx, query, userID).Scan(&longest)
	if err != nil {
		return 0, fmt.Errorf("query longest streak: %w", err)
	}
	return longest, nil
}

// RepairableYesterday reports whether the user is in the one situation this
// mechanic exists for: they read the day before yesterday, missed exactly
// yesterday, had a streak worth saving, and are off cooldown.
//
// Deliberately narrow. Repairing anything older than yesterday would turn a
// daily habit into a weekly one, and offering it to someone on a two-day streak
// teaches skipping before the habit has formed.
func (s *Store) RepairableYesterday(ctx context.Context, userID int64, minStreak, cooldownDays int) (bool, error) {
	query := userTimezoneCTE + `
		, today AS (
			SELECT (NOW() AT TIME ZONE (SELECT zone FROM tz))::date AS d
		),
		reading_dates AS (
			SELECT DISTINCT (read_at AT TIME ZONE (SELECT zone FROM tz))::date AS read_date
			FROM user_confirmed_read
			WHERE user_id = $1 AND pages_read > 0
			UNION
			SELECT repaired_date FROM streak_repairs WHERE user_id = $1
		),
		streak_calc AS (
			SELECT
				read_date,
				read_date - (ROW_NUMBER() OVER (ORDER BY read_date))::int AS streak_group
			FROM reading_dates
		),
		prior_streak AS (
			SELECT COUNT(*) AS len
			FROM streak_calc
			WHERE streak_group = (
				SELECT streak_group FROM streak_calc
				WHERE read_date = (SELECT d FROM today) - 2
				LIMIT 1
			)
		)
		SELECT
			NOT EXISTS (SELECT 1 FROM reading_dates WHERE read_date = (SELECT d FROM today) - 1)
			AND COALESCE((SELECT len FROM prior_streak), 0) >= $2
			AND NOT EXISTS (
				SELECT 1 FROM streak_repairs
				WHERE user_id = $1 AND created_at > NOW() - make_interval(days => $3)
			)`

	var repairable bool
	if err := s.db.QueryRow(ctx, query, userID, minStreak, cooldownDays).Scan(&repairable); err != nil {
		return false, fmt.Errorf("query repairable yesterday: %w", err)
	}
	return repairable, nil
}

// StreakAtRisk returns the length of the streak that ended the day before
// yesterday — the run a repair would put back together. It is what the offer
// promises ("your streak of 12 continues"), so it is counted the same way
// CurrentStreak counts, just anchored one day further back.
func (s *Store) StreakAtRisk(ctx context.Context, userID int64) (int, error) {
	query := userTimezoneCTE + `
		, today AS (
			SELECT (NOW() AT TIME ZONE (SELECT zone FROM tz))::date AS d
		),
		reading_dates AS (
			SELECT DISTINCT (read_at AT TIME ZONE (SELECT zone FROM tz))::date AS read_date
			FROM user_confirmed_read
			WHERE user_id = $1 AND pages_read > 0
			UNION
			SELECT repaired_date FROM streak_repairs WHERE user_id = $1
		),
		streak_calc AS (
			SELECT
				read_date,
				read_date - (ROW_NUMBER() OVER (ORDER BY read_date))::int AS streak_group
			FROM reading_dates
		)
		SELECT COALESCE(COUNT(*), 0)
		FROM streak_calc
		WHERE streak_group = (
			SELECT streak_group FROM streak_calc
			WHERE read_date = (SELECT d FROM today) - 2
			LIMIT 1
		)`

	var length int
	if err := s.db.QueryRow(ctx, query, userID).Scan(&length); err != nil {
		return 0, fmt.Errorf("query streak at risk: %w", err)
	}
	return length, nil
}

// RecordRepair marks the user's yesterday as repaid and reports whether this
// call is the one that did it, so the bot congratulates exactly once.
func (s *Store) RecordRepair(ctx context.Context, userID int64) (bool, error) {
	query := userTimezoneCTE + `
		INSERT INTO streak_repairs (user_id, repaired_date)
		SELECT $1, (NOW() AT TIME ZONE (SELECT zone FROM tz))::date - 1
		ON CONFLICT (user_id, repaired_date) DO NOTHING
		RETURNING 1`

	var inserted int
	err := s.db.QueryRow(ctx, query, userID).Scan(&inserted)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("record streak repair: %w", err)
	}
	return true, nil
}

// TotalPagesRead returns the user's all-time total of pages read.
func (s *Store) TotalPagesRead(ctx context.Context, userID int64) (int, error) {
	var total int
	err := s.db.QueryRow(ctx, `SELECT COALESCE(SUM(pages_read), 0) FROM user_confirmed_read WHERE user_id = $1`, userID).Scan(&total)
	if err != nil {
		return 0, fmt.Errorf("query total pages read: %w", err)
	}
	return total, nil
}

// TodayReadCount returns the number of confirmed reads with pages_read > 0 on
// the user's local day.
func (s *Store) TodayReadCount(ctx context.Context, userID int64) (int, error) {
	query := userTimezoneCTE + `
		SELECT COUNT(*) FROM user_confirmed_read
		WHERE user_id = $1
		  AND (read_at AT TIME ZONE (SELECT zone FROM tz))::date = (NOW() AT TIME ZONE (SELECT zone FROM tz))::date
		  AND pages_read > 0`

	var count int
	err := s.db.QueryRow(ctx, query, userID).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("query today read count: %w", err)
	}
	return count, nil
}

// TodayPagesRead returns total pages read on the user's local day.
func (s *Store) TodayPagesRead(ctx context.Context, userID int64) (int, error) {
	query := userTimezoneCTE + `
		SELECT COALESCE(SUM(pages_read), 0) FROM user_confirmed_read
		WHERE user_id = $1
		  AND (read_at AT TIME ZONE (SELECT zone FROM tz))::date = (NOW() AT TIME ZONE (SELECT zone FROM tz))::date`

	var total int
	err := s.db.QueryRow(ctx, query, userID).Scan(&total)
	if err != nil {
		return 0, fmt.Errorf("query today pages read: %w", err)
	}
	return total, nil
}

// WeeklyPagesRead returns total pages read since Monday in the user's local day.
func (s *Store) WeeklyPagesRead(ctx context.Context, userID int64) (int, error) {
	query := userTimezoneCTE + `
		SELECT COALESCE(SUM(pages_read), 0) FROM user_confirmed_read
		WHERE user_id = $1
		  AND (read_at AT TIME ZONE (SELECT zone FROM tz))::date >= date_trunc('week', (NOW() AT TIME ZONE (SELECT zone FROM tz))::date)::date`

	var total int
	err := s.db.QueryRow(ctx, query, userID).Scan(&total)
	if err != nil {
		return 0, fmt.Errorf("query weekly pages read: %w", err)
	}
	return total, nil
}

// CountStreakUsers returns the number of users with at least minStreak local
// days of consecutive reads as of the supplied date.
func (s *Store) CountStreakUsers(ctx context.Context, asOfDate string, minStreak int) (int, error) {
	query := `
		WITH daily_reads AS (
			SELECT r.user_id, (r.read_at AT TIME ZONE COALESCE(c.tz, 'UTC'))::date AS read_date
			FROM user_confirmed_read r
			JOIN users u ON u.id = r.user_id
			LEFT JOIN cities c ON c.name_normalized = LOWER(TRIM(u.city))
			WHERE r.read_at >= ($1::date - INTERVAL '31 days')
			  AND r.read_at <  ($1::date + INTERVAL '2 days')
			  AND r.pages_read > 0
			GROUP BY r.user_id, (r.read_at AT TIME ZONE COALESCE(c.tz, 'UTC'))::date
			UNION
			SELECT sr.user_id, sr.repaired_date
			FROM streak_repairs sr
			WHERE sr.repaired_date >= ($1::date - 31) AND sr.repaired_date <= ($1::date + 1)
		),
		bounded_reads AS (
			SELECT user_id, read_date
			FROM daily_reads
			WHERE read_date >= ($1::date - 30) AND read_date <= $1::date
		),
		streak_calc AS (
			SELECT
				user_id,
				read_date,
				read_date - (ROW_NUMBER() OVER (PARTITION BY user_id ORDER BY read_date))::int AS streak_group
			FROM bounded_reads
		),
		current_streaks AS (
			SELECT
				user_id,
				COUNT(*) AS streak_length
			FROM streak_calc
			GROUP BY user_id, streak_group
			HAVING MAX(read_date) >= $1::date
		)
		SELECT COUNT(*) FROM current_streaks WHERE streak_length >= $2`

	var count int
	err := s.db.QueryRow(ctx, query, asOfDate, minStreak).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("count streak users: %w", err)
	}
	return count, nil
}
