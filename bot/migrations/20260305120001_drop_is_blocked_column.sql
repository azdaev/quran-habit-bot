-- +goose Up
ALTER TABLE users DROP COLUMN IF EXISTS is_blocked;
-- +goose Down
-- Column is_blocked intentionally not restored; blocked_at is the source of truth.
SELECT 1;
