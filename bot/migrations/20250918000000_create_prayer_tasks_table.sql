-- +goose Up
CREATE TABLE prayer_tasks (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id),
    scheduled_time TIMESTAMP WITH TIME ZONE NOT NULL,
    prayer_name VARCHAR(20) NOT NULL CHECK (prayer_name IN ('fajr', 'dhuhr', 'asr', 'maghrib', 'isha')),
    status VARCHAR(20) NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'completed', 'failed', 'cancelled')),
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    attempts INTEGER DEFAULT 0,
    error_message TEXT,

    -- Prevent duplicate tasks for same user/prayer/day
    UNIQUE(user_id, scheduled_time, prayer_name)
);

-- Index for efficient querying of pending tasks
CREATE INDEX idx_prayer_tasks_pending ON prayer_tasks (status, scheduled_time) WHERE status = 'pending';

-- Index for user queries
CREATE INDEX idx_prayer_tasks_user_id ON prayer_tasks (user_id);

-- Index for cleanup queries
CREATE INDEX idx_prayer_tasks_created_at ON prayer_tasks (created_at);

-- +goose Down
DROP TABLE prayer_tasks;