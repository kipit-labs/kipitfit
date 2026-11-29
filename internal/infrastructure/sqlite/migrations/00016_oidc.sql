-- +goose Up
-- Who a user is at the OpenID Connect provider (kipitid) they sign in with; NULL for an account made here.
ALTER TABLE users ADD COLUMN subject TEXT;
CREATE UNIQUE INDEX users_subject ON users (subject);
-- The ID token a session was signed in with, sent back to the provider to sign out there too; '' for any other.
ALTER TABLE sessions ADD COLUMN id_token TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE sessions DROP COLUMN id_token;
DROP INDEX users_subject;
ALTER TABLE users DROP COLUMN subject;
