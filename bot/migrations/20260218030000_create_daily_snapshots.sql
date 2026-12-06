-- +goose Up
CREATE TABLE daily_snapshots (
    snapshot_date  DATE PRIMARY KEY,
    blocked_users  INTEGER,
    streak_7plus   INTEGER,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_daily_snapshots_date ON daily_snapshots(snapshot_date DESC);

-- +goose Down
DROP INDEX IF EXISTS idx_daily_snapshots_date;
DROP TABLE IF EXISTS daily_snapshots;
