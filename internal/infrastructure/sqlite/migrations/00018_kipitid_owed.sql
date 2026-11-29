-- +goose Up
-- Whether a linked account still owes kipitid its profile and friendships: set by a link, settled once kipitid took
-- them. Until then the sync keeps the account's profile, its visibility never wider. The accounts linked before
-- kipitfit knew kipitid owe them too.
ALTER TABLE users ADD COLUMN kipitid_owed INTEGER NOT NULL DEFAULT 0;
UPDATE users SET kipitid_owed = 1 WHERE subject IS NOT NULL AND email IS NOT NULL;

-- +goose Down
ALTER TABLE users DROP COLUMN kipitid_owed;
