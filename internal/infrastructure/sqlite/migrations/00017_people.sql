-- +goose NO TRANSACTION
-- +goose Up
-- Connected to kipitid, every person of the world has a user here, so friendships have someone to point to; those
-- who haven't signed in here yet have no email (kipitid never sends one). email becomes NULL-able, still unique.
-- SQLite changes a column only by rebuilding the table, with foreign keys off meanwhile so that the tables pointing
-- at users keep their rows.
PRAGMA foreign_keys = OFF;
BEGIN;
CREATE TABLE users_new (
    id            TEXT PRIMARY KEY,
    email         TEXT UNIQUE,
    name          TEXT NOT NULL DEFAULT '',
    password_hash TEXT NOT NULL,
    is_admin      INTEGER NOT NULL DEFAULT 0,
    language      TEXT NOT NULL DEFAULT '' CHECK (language IN ('', 'en', 'fr')),
    unit          TEXT NOT NULL DEFAULT 'kg' CHECK (unit IN ('kg', 'lb')),
    created_at    TEXT NOT NULL,
    visibility    TEXT NOT NULL DEFAULT 'friends' CHECK (visibility IN ('private', 'friends', 'public')),
    plates        TEXT,
    push_muted    TEXT,
    subject       TEXT,
    issuer        TEXT
) STRICT;
INSERT INTO users_new (id, email, name, password_hash, is_admin, language, unit, created_at, visibility, plates, push_muted, subject, issuer)
    SELECT id, email, name, password_hash, is_admin, language, unit, created_at, visibility, plates, push_muted, subject, issuer FROM users;
DROP TABLE users;
ALTER TABLE users_new RENAME TO users;
CREATE UNIQUE INDEX users_subject ON users (issuer, subject);
COMMIT;
PRAGMA foreign_keys = ON;

-- +goose Down
-- The people who never signed in here go: email is required again.
PRAGMA foreign_keys = OFF;
BEGIN;
DELETE FROM friendships WHERE user_a IN (SELECT id FROM users WHERE email IS NULL) OR user_b IN (SELECT id FROM users WHERE email IS NULL);
DELETE FROM users WHERE email IS NULL;
CREATE TABLE users_old (
    id            TEXT PRIMARY KEY,
    email         TEXT NOT NULL UNIQUE,
    name          TEXT NOT NULL DEFAULT '',
    password_hash TEXT NOT NULL,
    is_admin      INTEGER NOT NULL DEFAULT 0,
    language      TEXT NOT NULL DEFAULT '' CHECK (language IN ('', 'en', 'fr')),
    unit          TEXT NOT NULL DEFAULT 'kg' CHECK (unit IN ('kg', 'lb')),
    created_at    TEXT NOT NULL,
    visibility    TEXT NOT NULL DEFAULT 'friends' CHECK (visibility IN ('private', 'friends', 'public')),
    plates        TEXT,
    push_muted    TEXT,
    subject       TEXT,
    issuer        TEXT
) STRICT;
INSERT INTO users_old SELECT id, email, name, password_hash, is_admin, language, unit, created_at, visibility, plates, push_muted, subject, issuer FROM users;
DROP TABLE users;
ALTER TABLE users_old RENAME TO users;
CREATE UNIQUE INDEX users_subject ON users (issuer, subject);
COMMIT;
PRAGMA foreign_keys = ON;
