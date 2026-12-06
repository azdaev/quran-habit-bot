// Package testutil provides helpers for integration tests that need a real database.
//
// Usage:
//
//	pool := testutil.NewTestDB(t)
//	// pool is connected to a fresh Postgres 15 container, tables are created,
//	// and the container will be stopped via t.Cleanup.
//
// No environment variables are required — testcontainers-go spins up a container
// automatically using the local Docker daemon.
package testutil

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"
)

const minimalSchema = `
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
    last_reengagement_at TIMESTAMP,
    khatm_count          INT     NOT NULL DEFAULT 0,
    pages_this_circle    INT     NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS user_confirmed_read (
    id              BIGSERIAL   PRIMARY KEY,
    user_id         BIGINT      NOT NULL,
    read_at         TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    pages_received  INT         NOT NULL DEFAULT 0,
    pages_read      INT         NOT NULL DEFAULT 0
);

-- Canonical city → coords + IANA timezone. tz is used to bucket reads by the
-- user's local day in streak/daily queries (mirrors prod migrations).
-- A repaired day counts towards the streak like a real reading day; the pages
-- themselves stay recorded on the day they were actually read.
CREATE TABLE IF NOT EXISTS streak_repairs (
    id            BIGSERIAL   PRIMARY KEY,
    user_id       BIGINT      NOT NULL,
    repaired_date DATE        NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT unique_user_repaired_date UNIQUE (user_id, repaired_date)
);

CREATE TABLE IF NOT EXISTS cities (
    name_normalized TEXT PRIMARY KEY,
    lat             DOUBLE PRECISION NOT NULL,
    lng             DOUBLE PRECISION NOT NULL,
    tz              TEXT,
    geocoded_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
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

CREATE TABLE IF NOT EXISTS mushaf_file_ids (
    page_number  INT     PRIMARY KEY,
    file_id      VARCHAR NOT NULL DEFAULT '',
    file_id_dark VARCHAR
);
`

// NewTestDB starts a Postgres 15 container, creates the schema, and returns a pool.
// The container is terminated and the pool closed via t.Cleanup.
func NewTestDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()

	pgc, err := postgres.Run(ctx, "postgres:15-alpine",
		postgres.WithDatabase("quran_test"),
		postgres.WithUsername("postgres"),
		postgres.WithPassword("postgres"),
		testcontainers.WithWaitStrategy(
			wait.ForLog("database system is ready to accept connections").
				WithOccurrence(2).
				WithStartupTimeout(60*time.Second),
		),
	)
	if err != nil {
		t.Fatalf("testutil.NewTestDB: start container: %v", err)
	}

	t.Cleanup(func() {
		if err := pgc.Terminate(context.Background()); err != nil {
			t.Logf("testutil.NewTestDB: terminate container: %v", err)
		}
	})

	dsn, err := pgc.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		t.Fatalf("testutil.NewTestDB: connection string: %v", err)
	}

	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("testutil.NewTestDB: connect pool: %v", err)
	}

	t.Cleanup(pool.Close)

	if _, err := pool.Exec(ctx, minimalSchema); err != nil {
		t.Fatalf("testutil.NewTestDB: create schema: %v", err)
	}

	return pool
}

// CleanTables truncates all test tables. Call at the start of each subtest that
// needs a pristine state without spinning up a new container.
func CleanTables(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	_, err := pool.Exec(context.Background(),
		`TRUNCATE users, user_confirmed_read, broadcast_tasks, prayer_tasks, mushaf_file_ids RESTART IDENTITY CASCADE`)
	if err != nil {
		t.Fatalf("testutil.CleanTables: %v", err)
	}
}
