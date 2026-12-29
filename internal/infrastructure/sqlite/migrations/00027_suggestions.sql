-- +goose Up
-- Whether the live workout stops suggesting the next weight.
ALTER TABLE users ADD COLUMN suggest_off INTEGER NOT NULL DEFAULT 0;

-- How much a suggestion moves an exercise's weight by, per user, in grams; no row for the usual step of its equipment.
CREATE TABLE exercise_steps (
    user_id     TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    exercise_id TEXT NOT NULL REFERENCES exercises (id) ON DELETE CASCADE,
    step_g      INTEGER NOT NULL,
    PRIMARY KEY (user_id, exercise_id)
) STRICT;

-- +goose Down
DROP TABLE exercise_steps;
ALTER TABLE users DROP COLUMN suggest_off;
