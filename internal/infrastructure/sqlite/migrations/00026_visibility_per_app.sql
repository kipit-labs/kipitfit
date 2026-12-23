-- +goose Up
-- visibility stays the one in force, which every query reads. kipitid_visibility is the last one a sync brought, NULL
-- until the first after the account is linked. visibility_from is whose choice visibility is: kipitid's, followed; the
-- account's own, kept when it was linked (link), which kipitid only makes stricter; or picked here (app), which it
-- doesn't change. link_visibility is what the sync's person had when an account took their place, until the link is
-- settled.
ALTER TABLE users ADD COLUMN kipitid_visibility TEXT CHECK (kipitid_visibility IN ('private', 'friends', 'public'));
ALTER TABLE users ADD COLUMN visibility_from TEXT NOT NULL DEFAULT 'kipitid' CHECK (visibility_from IN ('kipitid', 'link', 'app'));
ALTER TABLE users ADD COLUMN link_visibility TEXT CHECK (link_visibility IN ('private', 'friends', 'public'));
-- Whoever a sync reached already follows kipitid. A link still owed may not have been: its own may be stricter.
UPDATE users SET kipitid_visibility = visibility
WHERE link_owed = 0
  AND EXISTS (SELECT 1 FROM settings WHERE key = 'kipitid_cursor')
  AND id IN (SELECT user_id FROM identities WHERE issuer NOT LIKE 'left:%');

-- +goose Down
ALTER TABLE users DROP COLUMN link_visibility;
ALTER TABLE users DROP COLUMN visibility_from;
ALTER TABLE users DROP COLUMN kipitid_visibility;
