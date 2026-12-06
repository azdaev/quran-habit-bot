-- +goose Up
CREATE TABLE mushaf_file_ids (
    page_number INTEGER PRIMARY KEY,
    file_id TEXT NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

-- +goose Down
DROP TABLE mushaf_file_ids;
