-- +goose Up
-- IANA timezone name (e.g. 'Europe/Moscow') resolved from the city's coordinates.
-- Used to bucket reads by the user's LOCAL calendar day instead of UTC, so streaks
-- and per-day stats are correct for users whose reading time straddles UTC midnight
-- (e.g. early-morning Fajr readers east of UTC). NULL means "unknown" → callers fall
-- back to UTC. Backfilled at backend startup via latlong lookup; new rows set it on upsert.
ALTER TABLE cities ADD COLUMN IF NOT EXISTS tz TEXT;

-- +goose Down
ALTER TABLE cities DROP COLUMN IF EXISTS tz;
