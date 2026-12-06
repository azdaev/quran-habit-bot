-- +goose Up
ALTER TABLE user_confirmed_read
    ADD COLUMN pages_per_prayer INT NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE user_confirmed_read
    DROP COLUMN pages_per_prayer;
