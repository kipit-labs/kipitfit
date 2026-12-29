-- +goose Up
-- A program: routines done in order, that many weeks over. started_at is when the one being followed was started, NULL
-- for the others.
CREATE TABLE programs (
    id         TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name       TEXT NOT NULL,
    weeks      INTEGER NOT NULL,
    started_at TEXT,
    created_at TEXT NOT NULL
) STRICT;

CREATE INDEX programs_user ON programs (user_id);
-- One followed at a time.
CREATE UNIQUE INDEX programs_active ON programs (user_id) WHERE started_at IS NOT NULL;

-- The workouts of each week. A deleted routine takes its days along: the others keep their positions.
CREATE TABLE program_days (
    program_id TEXT NOT NULL REFERENCES programs (id) ON DELETE CASCADE,
    position   INTEGER NOT NULL,
    routine_id TEXT NOT NULL REFERENCES routines (id) ON DELETE CASCADE,
    PRIMARY KEY (program_id, position)
) STRICT;

CREATE INDEX program_days_routine ON program_days (routine_id);

-- The days done since the program was started, week from 0 and day a position in program_days.
CREATE TABLE program_sessions (
    program_id TEXT NOT NULL REFERENCES programs (id) ON DELETE CASCADE,
    week       INTEGER NOT NULL,
    day        INTEGER NOT NULL,
    workout_id TEXT NOT NULL UNIQUE REFERENCES workouts (id) ON DELETE CASCADE,
    PRIMARY KEY (program_id, week, day)
) STRICT;

-- +goose Down
DROP TABLE program_sessions;
DROP TABLE program_days;
DROP TABLE programs;
