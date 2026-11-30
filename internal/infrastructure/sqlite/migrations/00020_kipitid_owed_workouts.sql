-- +goose Up
-- A link no longer sends kipitid the account's profile: the sync writes kipitid's onto it. The links connected to
-- kipitid that it hasn't settled yet would have sent theirs, so their workouts that follow the account's visibility
-- (the stricter of the two since the link) keep it. Not connected yet, the sync keeps them on its first snapshot.
UPDATE workouts SET visibility = (SELECT u.visibility FROM users AS u WHERE u.id = workouts.user_id)
WHERE visibility IS NULL
  AND user_id IN (SELECT id FROM users WHERE kipitid_owed = 1)
  AND EXISTS (SELECT 1 FROM settings WHERE key = 'kipitid_cursor');
-- Not connected yet, the accounts the provider made owe kipitid their profile too, as those linked do: its first
-- snapshot then keeps their workouts' visibility the same way.
UPDATE users SET kipitid_owed = 1
WHERE subject IS NOT NULL AND email IS NOT NULL
  AND NOT EXISTS (SELECT 1 FROM settings WHERE key = 'kipitid_cursor');

-- +goose Down
-- Which workouts followed the account's visibility before is gone: they keep the one they were given.
SELECT 1;
