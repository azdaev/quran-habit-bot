-- +goose Up
ALTER TABLE users
ADD COLUMN remove_last_message BOOLEAN NOT NULL DEFAULT TRUE;

-- +goose Down
ALTER TABLE users
DROP COLUMN remove_last_message;
