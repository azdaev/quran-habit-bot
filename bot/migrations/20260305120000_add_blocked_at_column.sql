-- +goose Up
ALTER TABLE users
    ADD COLUMN blocked_at TIMESTAMPTZ NULL;

-- +goose Down
ALTER TABLE users
    DROP COLUMN blocked_at;

