-- +goose Up
CREATE TABLE user_confirmed_read (
    id SERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id),
    read_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_user_confirmed_read_user_id ON user_confirmed_read(user_id);
CREATE INDEX idx_user_confirmed_read_read_at ON user_confirmed_read(read_at);

-- +goose Down
DROP TABLE IF EXISTS user_confirmed_read;