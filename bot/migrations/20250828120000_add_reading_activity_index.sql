-- +goose Up
CREATE INDEX idx_user_confirmed_read_activity ON user_confirmed_read(user_id, read_at DESC);

-- +goose Down
DROP INDEX IF EXISTS idx_user_confirmed_read_activity;