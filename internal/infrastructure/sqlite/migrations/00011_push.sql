-- +goose Up
-- Browsers that receive a user's push notifications, one per device; p256dh and auth are the keys the browser
-- decrypts with. An endpoint is one browser: it moves to whoever signs in on it.
CREATE TABLE push_subscriptions (
    id         TEXT PRIMARY KEY,
    user_id    TEXT NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    name       TEXT NOT NULL,
    endpoint   TEXT NOT NULL UNIQUE,
    p256dh     TEXT NOT NULL,
    auth       TEXT NOT NULL,
    created_at TEXT NOT NULL
) STRICT;

CREATE INDEX push_subscriptions_user ON push_subscriptions (user_id);

-- The server's own values, such as its VAPID key pair, made on first use.
CREATE TABLE settings (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
) STRICT;

-- The notification kinds a user turned off, JSON; NULL for none.
ALTER TABLE users ADD COLUMN push_muted TEXT;

-- +goose Down
ALTER TABLE users DROP COLUMN push_muted;
DROP TABLE settings;
DROP TABLE push_subscriptions;
