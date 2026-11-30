-- +goose Up
-- The kipitid session a session was signed in from (the ID token's sid): signing out of that one ends this one. ''
-- for any other, and for those from before kipitid said: any sign-out of the user at kipitid ends them.
ALTER TABLE sessions ADD COLUMN sid TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE sessions DROP COLUMN sid;
