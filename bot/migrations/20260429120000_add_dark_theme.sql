-- +goose Up
ALTER TABLE users
    ADD COLUMN theme TEXT NOT NULL DEFAULT 'auto';

ALTER TABLE mushaf_file_ids
    ADD COLUMN file_id_dark TEXT;

-- +goose Down
ALTER TABLE users
    DROP COLUMN theme;

ALTER TABLE mushaf_file_ids
    DROP COLUMN file_id_dark;
