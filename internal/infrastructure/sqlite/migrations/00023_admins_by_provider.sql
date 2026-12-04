-- +goose Up
-- Whether kipitid made the admin row (by_provider): kipitid's sync gives and takes only those, never one of
-- kipitfit's own, and the last own admin stays. An admin with a kipitid identity held the group through kipitid, and
-- nothing tells which were made here: all of them become kipitid's, unless that leaves no own admin, when the oldest
-- admin stays own.
ALTER TABLE user_groups ADD COLUMN by_provider INTEGER NOT NULL DEFAULT 0 CHECK (by_provider IN (0, 1));
UPDATE user_groups SET by_provider = 1
WHERE name = 'admin' AND EXISTS (SELECT 1 FROM identities i WHERE i.user_id = user_groups.user_id);
UPDATE user_groups SET by_provider = 0
WHERE name = 'admin'
  AND NOT EXISTS (SELECT 1 FROM user_groups o WHERE o.name = 'admin' AND o.by_provider = 0)
  AND user_id = (SELECT o.user_id FROM user_groups o JOIN users u ON u.id = o.user_id
                 WHERE o.name = 'admin' ORDER BY u.created_at, u.id LIMIT 1);

-- +goose Down
ALTER TABLE user_groups DROP COLUMN by_provider;
