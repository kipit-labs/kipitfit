-- +goose Up
-- One value per row, in the kind's base unit: grams, tenths of a percent, millimetres.
CREATE TABLE measurements (
    id          TEXT PRIMARY KEY,
    user_id     TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind        TEXT NOT NULL,
    value       INTEGER NOT NULL CHECK (value > 0),
    measured_at TEXT NOT NULL
) STRICT;

CREATE INDEX measurements_user ON measurements (user_id, kind, measured_at);

-- +goose Down
DROP TABLE measurements;
