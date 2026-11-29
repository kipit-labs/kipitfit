-- +goose Up
-- Who a user is at the OpenID Connect provider (kipitid) they sign in with, a subject unique at its issuer; both NULL
-- for an account made here.
ALTER TABLE users ADD COLUMN subject TEXT;
ALTER TABLE users ADD COLUMN issuer TEXT;
CREATE UNIQUE INDEX users_subject ON users (issuer, subject);
-- The ID token a session was signed in with, sent back to the provider to sign out there too; '' for any other.
ALTER TABLE sessions ADD COLUMN id_token TEXT NOT NULL DEFAULT '';
-- When the provider last checked who signed in, for a session signed in there: an account without a password
-- deletes itself only right after that. NULL for any other.
ALTER TABLE sessions ADD COLUMN auth_at TEXT;
-- Whether the provider made the person admin at this sign-in (kipitid does only after a second factor): an account
-- it made is admin only in such sessions. 0 for any other.
ALTER TABLE sessions ADD COLUMN admin INTEGER NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE sessions DROP COLUMN admin;
ALTER TABLE sessions DROP COLUMN auth_at;
ALTER TABLE sessions DROP COLUMN id_token;
DROP INDEX users_subject;
ALTER TABLE users DROP COLUMN issuer;
ALTER TABLE users DROP COLUMN subject;
