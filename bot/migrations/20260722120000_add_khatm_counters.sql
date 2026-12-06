-- +goose Up
ALTER TABLE users
    ADD COLUMN khatm_count INT NOT NULL DEFAULT 0,
    ADD COLUMN pages_this_circle INT NOT NULL DEFAULT 0;

COMMENT ON COLUMN users.khatm_count IS 'Completed read-throughs: circles that wrapped past page 604 with at least 604 confirmed pages read inside the circle.';
COMMENT ON COLUMN users.pages_this_circle IS 'Confirmed pages read since the last wrap to page 1. Reset to 0 on every wrap.';

-- No backfill. Past circles cannot be reconstructed: user_confirmed_read holds
-- page counts, not positions, so there is no way to tell a full read-through
-- from 604 pages of re-reading the first juz. Everyone starts at 0 and earns
-- the first khatm from here on.

-- +goose Down
ALTER TABLE users
    DROP COLUMN khatm_count,
    DROP COLUMN pages_this_circle;
