-- +goose Up
-- Pages are delivered as photos from now on (inline preview, collage albums,
-- full 878x1641 kept by Telegram). A photo file_id is a different object from
-- a document file_id, so it gets its own columns; the document columns stay
-- as the delivery fallback until every page is re-seeded with `seed-mushaf`.
ALTER TABLE mushaf_file_ids
    ADD COLUMN photo_file_id TEXT,
    ADD COLUMN photo_file_id_dark TEXT;

-- file_id used to be NOT NULL, which forced the dark-only insert to store ''.
-- With four independent columns every upsert writes exactly one of them.
ALTER TABLE mushaf_file_ids ALTER COLUMN file_id DROP NOT NULL;
UPDATE mushaf_file_ids SET file_id = NULL WHERE file_id = '';

-- +goose Down
UPDATE mushaf_file_ids SET file_id = '' WHERE file_id IS NULL;
ALTER TABLE mushaf_file_ids ALTER COLUMN file_id SET NOT NULL;
ALTER TABLE mushaf_file_ids
    DROP COLUMN photo_file_id,
    DROP COLUMN photo_file_id_dark;
