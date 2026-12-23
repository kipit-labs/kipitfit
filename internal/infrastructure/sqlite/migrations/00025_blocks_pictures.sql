-- +goose Up
CREATE TABLE blocks (
    blocker_id TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    blocked_id TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at TEXT NOT NULL,
    PRIMARY KEY (blocker_id, blocked_id)
) STRICT;
CREATE INDEX blocks_blocked ON blocks (blocked_id);
ALTER TABLE users ADD COLUMN picture TEXT NOT NULL DEFAULT '';
-- +goose Down
ALTER TABLE users DROP COLUMN picture;
DROP TABLE blocks;
