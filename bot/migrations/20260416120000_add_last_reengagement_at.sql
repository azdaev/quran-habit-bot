-- +goose Up
ALTER TABLE users
    ADD COLUMN last_reengagement_at TIMESTAMPTZ NULL;

-- +goose Down
ALTER TABLE users
    DROP COLUMN last_reengagement_at;
