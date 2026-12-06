-- +goose Up
ALTER TABLE users ALTER COLUMN pages_per_prayer SET DEFAULT 1;

-- +goose Down
ALTER TABLE users ALTER COLUMN pages_per_prayer SET DEFAULT 2;
