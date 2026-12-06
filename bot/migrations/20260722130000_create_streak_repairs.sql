-- +goose Up
-- A repaired day is a day the user missed and paid back by reading double the
-- next day. It counts towards the streak exactly like a real reading day, but
-- the pages themselves stay recorded on the day they were actually read.
CREATE TABLE IF NOT EXISTS streak_repairs (
    id            BIGSERIAL   PRIMARY KEY,
    user_id       BIGINT      NOT NULL,
    repaired_date DATE        NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CONSTRAINT unique_user_repaired_date UNIQUE (user_id, repaired_date)
);

-- Streak queries union this table per user; the cooldown check scans by recency.
CREATE INDEX IF NOT EXISTS idx_streak_repairs_user_created ON streak_repairs (user_id, created_at DESC);

-- +goose Down
DROP TABLE IF EXISTS streak_repairs;
