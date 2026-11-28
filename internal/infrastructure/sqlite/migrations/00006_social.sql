-- +goose Up
-- Who sees a user's workouts: 'friends' until they pick.
ALTER TABLE users ADD COLUMN visibility TEXT NOT NULL DEFAULT 'friends' CHECK (visibility IN ('private', 'friends', 'public'));

-- A workout's own visibility; NULL follows its owner's.
ALTER TABLE workouts ADD COLUMN visibility TEXT CHECK (visibility IN ('private', 'friends', 'public'));

-- One row per pair (user_a < user_b): a request from requested_by until accepted_at is set.
CREATE TABLE friendships (
    user_a       TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    user_b       TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    requested_by TEXT NOT NULL CHECK (requested_by IN (user_a, user_b)),
    created_at   TEXT NOT NULL,
    accepted_at  TEXT,
    PRIMARY KEY (user_a, user_b),
    CHECK (user_a < user_b)
) STRICT;

CREATE INDEX friendships_user_b ON friendships (user_b);

-- +goose Down
DROP TABLE friendships;
ALTER TABLE workouts DROP COLUMN visibility;
ALTER TABLE users DROP COLUMN visibility;
