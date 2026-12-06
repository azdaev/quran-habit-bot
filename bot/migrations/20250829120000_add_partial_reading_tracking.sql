-- +goose Up
-- Add columns for tracking partial reading
ALTER TABLE user_confirmed_read 
ADD COLUMN pages_received INT NOT NULL DEFAULT 0,
ADD COLUMN pages_read INT NOT NULL DEFAULT 0;

-- Migrate data from existing pages_per_prayer column to new columns
UPDATE user_confirmed_read 
SET pages_received = pages_per_prayer, 
    pages_read = pages_per_prayer;

-- Remove the old column after data migration
ALTER TABLE user_confirmed_read 
DROP COLUMN pages_per_prayer;

-- +goose Down
-- Restore old structure
ALTER TABLE user_confirmed_read 
ADD COLUMN pages_per_prayer INT NOT NULL DEFAULT 0;

-- Migrate data back (assuming full reading)
UPDATE user_confirmed_read 
SET pages_per_prayer = pages_read;

-- Drop new columns
ALTER TABLE user_confirmed_read 
DROP COLUMN pages_received,
DROP COLUMN pages_read;