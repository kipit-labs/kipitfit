-- +goose Up
-- Someone's id at kipitid, which their generated avatar is drawn from; '' for whoever isn't kipitid's. Not filled here:
-- identities may hold another provider's subjects, an email at some, and only the server knows which issuer is
-- kipitid (People.FillAvatarIDs).
ALTER TABLE users ADD COLUMN avatar_id TEXT NOT NULL DEFAULT '';
-- +goose Down
ALTER TABLE users DROP COLUMN avatar_id;
