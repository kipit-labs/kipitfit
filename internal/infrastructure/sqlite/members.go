package sqlite

import (
	"cmp"
	"context"
	"database/sql"
	"errors"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/kipit-labs/kipitid/social"
	"github.com/uptrace/bun"
)

// HandOver links i to account i.UserID in place of the person kipitid's sync made for i, who never signed in here, if
// any: their friendships and blocks move onto the account and their profile, kipitid's, becomes the account's, in this
// transaction, so no later sync has to bring them back. The account keeps its own visibility: the person's may be out
// of date, SettleLink takes it. The account then owes kipitid the link.
func (s *Store) HandOver(ctx context.Context, i accounts.ExternalIdentity) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		person, err := takePerson(ctx, tx, i)
		if err != nil {
			return err
		}
		q := tx.NewUpdate().Model((*userRow)(nil)).Set("link_owed = 1, kipitid_visibility = NULL")
		if person != nil {
			q = q.Set("name = ?", person.Name).Set("language = ?", person.Language).Set("unit = ?", person.Unit).
				Set("link_visibility = ?", person.KipitidVisibility).Set("kipitid_banned = ?", person.KipitidBanned).Set("picture = ?", person.Picture).
				Set("avatar_id = ?", person.AvatarID).
				Set("sessions_revoked_at = ?", person.SessionsRevokedAt)
		}
		if err := affected(q.Where("id = ?", i.UserID).Exec(ctx)); err != nil {
			return err
		}
		_, err = linkFirst(ctx, tx, i)
		return err
	})
}

func (s *Store) OwedLinks(ctx context.Context) ([]string, error) {
	var ids []string
	err := s.db.NewSelect().Model((*userRow)(nil)).Column("id").Where("link_owed = 1 AND email IS NOT NULL").Order("id").Scan(ctx, &ids)
	return ids, mapErr(err)
}

// SettleLink also takes the visibility the person had at kipitid when nothing wrote it since: the sync that just ended
// (kipitid.Linked) brought no change of theirs, so it is current, and none may come for long.
func (s *Store) SettleLink(ctx context.Context, id string) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		var u userRow
		if err := tx.NewSelect().Model(&u).Where("id = ?", id).Scan(ctx); err != nil {
			return mapErr(err)
		}
		if u.KipitidVisibility == "" && u.LinkVisibility != "" {
			if err := follow(ctx, tx, id, u.LinkVisibility); err != nil {
				return err
			}
		}
		return affected(tx.NewUpdate().Model((*userRow)(nil)).Set("link_owed = 0, link_visibility = NULL").Where("id = ?", id).Exec(ctx))
	})
}

// follow writes v, the visibility kipitid has for user id, by whose choice theirs is (migration 26): nobody's workouts
// show to more people than before unless they follow kipitid, or asked. The first v after a link that isn't the
// account's own doesn't start following: the stricter of the two holds.
func follow(ctx context.Context, tx bun.Tx, id string, v social.Visibility) error {
	_, err := tx.NewRaw(`UPDATE users SET kipitid_visibility = ?0,
		visibility_from = CASE WHEN visibility_from = 'kipitid' AND kipitid_visibility IS NULL AND visibility <> ?0
			THEN 'link' ELSE visibility_from END,
		visibility = CASE
			WHEN visibility_from = 'app' THEN visibility
			WHEN visibility_from = 'kipitid' AND kipitid_visibility IS NOT NULL THEN ?0
			WHEN 'private' IN (visibility, ?0) THEN 'private'
			WHEN 'friends' IN (visibility, ?0) THEN 'friends'
			ELSE 'public' END
		WHERE id = ?1`, v, id).Exec(ctx)
	return mapErr(err)
}

// takePerson moves the friendships and blocks of the person kipitid's sync made for i, if any, onto account i.UserID, deletes the
// person (and their identity), and returns them (nil without one). Where the account has a friendship with the same
// person, accepted wins over pending.
func takePerson(ctx context.Context, tx bun.Tx, i accounts.ExternalIdentity) (*userRow, error) {
	id := i.UserID
	var person userRow
	err := tx.NewSelect().Model(&person).Where("u.email IS NULL").
		Where("u.id IN (SELECT user_id FROM identities WHERE issuer = ? AND subject = ?)", i.Issuer, i.Subject).Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	} else if err != nil {
		return nil, mapErr(err)
	}
	var fs []friendshipRow
	if err := tx.NewSelect().Model(&fs).Where("? IN (user_a, user_b)", person.ID).Scan(ctx); err != nil {
		return nil, mapErr(err)
	}
	for _, f := range fs {
		other := f.UserA
		if other == person.ID {
			other = f.UserB
		}
		if other == id {
			continue
		}
		moved := f
		moved.UserA, moved.UserB = pair(id, other)
		if moved.RequestedBy == person.ID {
			moved.RequestedBy = id
		}
		var have friendshipRow
		err := tx.NewSelect().Model(&have).Where("user_a = ? AND user_b = ?", moved.UserA, moved.UserB).Scan(ctx)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			_, err = tx.NewInsert().Model(&moved).Exec(ctx)
		case err == nil && have.AcceptedAt == nil && moved.AcceptedAt != nil:
			_, err = tx.NewUpdate().Model(&moved).WherePK().Exec(ctx)
		}
		if err != nil {
			return nil, mapErr(err)
		}
	}
	if err := takeBlocks(ctx, tx, id, person.ID); err != nil {
		return nil, err
	}
	_, err = tx.NewDelete().Model((*userRow)(nil)).Where("id = ?", person.ID).Exec(ctx)
	return &person, mapErr(err)
}

// LeaveUser deletes the user, which every table with a user column cascades, and makes them again as kipitid's
// person, with their identity, friendships and blocks; an account with no identity, or only one kept from a kipitid the app
// left, is only deleted. One transaction reads the identities and decides, so a link at the same time can't turn a
// leave into a deletion. ErrConflict for the last admin (keepsAdmin).
func (s *Store) LeaveUser(ctx context.Context, id string) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		var u userRow
		if err := tx.NewSelect().Model(&u).Where("id = ?", id).Scan(ctx); err != nil {
			return mapErr(err)
		}
		// Transactions run one at a time (one connection): nothing changes the admins between this check and the delete.
		var keeps bool
		if err := tx.NewRaw("SELECT "+keepsAdmin, id).Scan(ctx, &keeps); err != nil {
			return mapErr(err)
		} else if !keeps {
			return accounts.ErrConflict
		}
		var is []identityRow
		if err := tx.NewSelect().Model(&is).Where("user_id = ? AND issuer NOT LIKE ?", id, keptIssuers).Scan(ctx); err != nil {
			return mapErr(err)
		}
		if len(is) == 0 {
			_, err := tx.NewDelete().Model((*userRow)(nil)).Where("id = ?", id).Exec(ctx)
			return mapErr(err)
		}
		// Those kipitid knows only: with an account made here and never linked, the friendship is the account's.
		var fs []friendshipRow
		if err := tx.NewSelect().Model(&fs).Where("? IN (user_a, user_b)", id).
			Where("EXISTS (SELECT 1 FROM identities AS o WHERE o.user_id = CASE WHEN user_a = ? THEN user_b ELSE user_a END AND o.issuer NOT LIKE ?)", id, keptIssuers).
			Scan(ctx); err != nil {
			return mapErr(err)
		}
		// All of them, those with accounts never linked too: a block lost here would show them to each other again.
		var bs []blockRow
		if err := tx.NewSelect().Model(&bs).Where("? IN (blocker_id, blocked_id)", id).Scan(ctx); err != nil {
			return mapErr(err)
		}
		if _, err := tx.NewDelete().Model((*userRow)(nil)).Where("id = ?", id).Exec(ctx); err != nil {
			return mapErr(err)
		}
		// kipitid's again, not the one picked here.
		visibility := cmp.Or(u.KipitidVisibility, social.VisibilityPrivate)
		person := userRow{ID: u.ID, Name: u.Name, Language: u.Language, Unit: u.Unit, Visibility: visibility, KipitidVisibility: u.KipitidVisibility,
			CreatedAt: u.CreatedAt, SessionsRevokedAt: u.SessionsRevokedAt, KipitidBanned: u.KipitidBanned, Picture: u.Picture, AvatarID: u.AvatarID}
		if _, err := tx.NewInsert().Model(&person).Exec(ctx); err != nil {
			return mapErr(err)
		}
		if _, err := tx.NewInsert().Model(&is).Exec(ctx); err != nil {
			return mapErr(err)
		}
		if len(fs) > 0 {
			if _, err := tx.NewInsert().Model(&fs).Exec(ctx); err != nil {
				return mapErr(err)
			}
		}
		if len(bs) > 0 {
			_, err := tx.NewInsert().Model(&bs).Exec(ctx)
			return mapErr(err)
		}
		return nil
	})
}
