-- +goose Up
-- Which exercise a name from another app's export was imported as, per user.
CREATE TABLE import_mappings (
    user_id     TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name        TEXT NOT NULL,
    exercise_id TEXT NOT NULL REFERENCES exercises (id) ON DELETE CASCADE,
    PRIMARY KEY (user_id, name)
) STRICT;

-- +goose Down
DROP TABLE import_mappings;
