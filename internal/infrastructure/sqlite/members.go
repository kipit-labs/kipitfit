package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/kipit-labs/kipitid/social"
	"github.com/uptrace/bun"
)

// HandOver links i to account i.UserID in place of the person kipitid's sync made for i, who never signed in here, if
// any: their friendships and blocks move onto the account and their profile, kipitid's, becomes the account's, in this
// transaction, so no later sync has to bring them back. The account then owes kipitid the link.
func (s *Store) HandOver(ctx context.Context, i accounts.ExternalIdentity) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		person, err := takePerson(ctx, tx, i)
		if err != nil {
			return err
		}
		var theirs social.Visibility // not known yet without the person
		if person != nil {
			theirs = person.Visibility
		}
		if err := keepVisibility(ctx, tx, i.UserID, theirs); err != nil {
			return err
		}
		q := tx.NewUpdate().Model((*userRow)(nil)).Set("link_owed = 1")
		if person != nil {
			q = q.Set("name = ?", person.Name).Set("language = ?", person.Language).Set("unit = ?", person.Unit).
				Set("visibility = ?", person.Visibility).Set("kipitid_banned = ?", person.KipitidBanned).Set("picture = ?", person.Picture).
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

func (s *Store) SettleLink(ctx context.Context, id string) error {
	return affected(s.db.NewUpdate().Model((*userRow)(nil)).Set("link_owed = 0").Where("id = ?", id).Exec(ctx))
}

// keepVisibility pins the workouts of account id that follow its visibility to it when kipitid's, about to become
// the account's, is wider, or not known yet ("" theirs): the link shows them to no one new. Otherwise they keep
// following it, stricter ones included.
func keepVisibility(ctx context.Context, db bun.IDB, id string, theirs social.Visibility) error {
	q := db.NewUpdate().Model((*workoutRow)(nil)).Set("visibility = (SELECT visibility FROM users WHERE id = ?)", id).
		Where("user_id = ? AND visibility IS NULL", id)
	if theirs != "" {
		q = q.Where(rank("?")+" > "+rank("(SELECT visibility FROM users WHERE id = ?)"), theirs, id)
	}
	_, err := q.Exec(ctx)
	return mapErr(err)
}

// rank is the SQL of how widely visibility v shows a workout: private, then friends, then public. An unknown value
// ranks widest, so one from kipitid errs toward keeping; users.visibility's CHECK allows no unknown one.
func rank(v string) string {
	return "CASE " + v + " WHEN 'private' THEN 0 WHEN 'friends' THEN 1 ELSE 2 END"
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
		person := userRow{ID: u.ID, Name: u.Name, Language: u.Language, Unit: u.Unit, Visibility: u.Visibility,
			CreatedAt: u.CreatedAt, SessionsRevokedAt: u.SessionsRevokedAt, KipitidBanned: u.KipitidBanned, Picture: u.Picture}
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
