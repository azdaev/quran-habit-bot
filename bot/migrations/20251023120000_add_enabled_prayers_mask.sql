-- +goose Up
-- Add enabled_prayers_mask column to users table
-- Default value 31 = all 5 prayers enabled (00011111 in binary)
-- Fajr = 1, Dhuhr = 2, Asr = 4, Maghrib = 8, Isha = 16
ALTER TABLE users ADD COLUMN enabled_prayers_mask INTEGER NOT NULL DEFAULT 31;

-- +goose Down
ALTER TABLE users DROP COLUMN enabled_prayers_mask;
