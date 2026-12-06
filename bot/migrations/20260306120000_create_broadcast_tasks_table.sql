-- +goose Up
CREATE TABLE broadcast_tasks (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id),
    message_text TEXT NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'completed', 'failed', 'cancelled')),
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    attempts INTEGER DEFAULT 0,
    error_message TEXT
);

CREATE INDEX idx_broadcast_tasks_pending ON broadcast_tasks (status, created_at) WHERE status = 'pending';

-- +goose Down
DROP TABLE broadcast_tasks;
