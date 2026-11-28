-- +goose Up
-- One kudos per user per workout.
CREATE TABLE kudos (
    workout_id TEXT NOT NULL REFERENCES workouts (id) ON DELETE CASCADE,
    user_id    TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at TEXT NOT NULL,
    PRIMARY KEY (workout_id, user_id)
) STRICT;

CREATE TABLE comments (
    id         TEXT PRIMARY KEY,
    workout_id TEXT NOT NULL REFERENCES workouts (id) ON DELETE CASCADE,
    user_id    TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    body       TEXT NOT NULL,
    created_at TEXT NOT NULL
) STRICT;

CREATE INDEX comments_workout ON comments (workout_id, created_at);

-- +goose Down
DROP TABLE comments;
DROP TABLE kudos;
