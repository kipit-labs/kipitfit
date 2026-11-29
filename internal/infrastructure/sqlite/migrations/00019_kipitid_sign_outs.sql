-- +goose Up
-- kipitid's last sign-out everywhere of the user (NULL for none) and whether it bans them: the sign-ins it made
-- before either start no session here.
ALTER TABLE users ADD COLUMN sessions_revoked_at TEXT;
ALTER TABLE users ADD COLUMN banned INTEGER NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE users DROP COLUMN banned;
ALTER TABLE users DROP COLUMN sessions_revoked_at;
