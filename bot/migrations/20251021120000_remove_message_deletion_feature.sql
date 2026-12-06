-- +goose Up
-- Remove message deletion feature completely
DROP TABLE IF EXISTS messages;
ALTER TABLE users DROP COLUMN IF EXISTS remove_last_message;

-- +goose Down
-- Restore message deletion feature
CREATE TABLE messages (
    id SERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id),
    message_id BIGINT NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_messages_user_id ON messages(user_id);

ALTER TABLE users ADD COLUMN remove_last_message BOOLEAN DEFAULT FALSE;
