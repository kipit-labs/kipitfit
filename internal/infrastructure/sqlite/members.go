package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"github.com/kipit-labs/kipitid/social"
	"github.com/uptrace/bun"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

func (s *Store) ListUsers(ctx context.Context) ([]domain.User, error) {
	var rows []userRow
	if err := s.db.NewSelect().Model(&rows).OrderExpr("lower(name), id").Scan(ctx); err != nil {
		return nil, mapErr(err)
	}
	out := make([]domain.User, len(rows))
	for i, r := range rows {
		out[i] = r.domain()
	}
	return out, nil
}

func (s *Store) SetAdmin(ctx context.Context, id string, admin bool) error {
	res, err := s.db.NewUpdate().Model((*userRow)(nil)).Set("is_admin = ?", admin).Where("id = ?", id).Exec(ctx)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// LinkSubject takes the place of the person kipitid's sync made for subject, who never signed in here: their
// friendships move onto the account, in this transaction, so no later sync has to bring them back, and their profile,
// kipitid's, becomes the account's.
func (s *Store) LinkSubject(ctx context.Context, id, issuer, subject string, kipitid bool) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		person, err := takePerson(ctx, tx, id, issuer, subject)
		if err != nil {
			return err
		}
		if kipitid {
			var theirs social.Visibility // not known yet without the person
			if person != nil {
				theirs = person.Visibility
			}
			if err := keepVisibility(ctx, tx, id, theirs); err != nil {
				return err
			}
		}
		q := tx.NewUpdate().Model((*userRow)(nil)).Set("issuer = ?", issuer).Set("subject = ?", subject).Set("kipitid_owed = 1")
		if person != nil {
			q = q.Set("name = ?", person.Name).Set("language = ?", person.Language).Set("unit = ?", person.Unit).
				Set("visibility = ?", person.Visibility).Set("banned = ?", person.Banned)
			if !person.SessionsRevokedAt.IsZero() {
				q = q.Set("sessions_revoked_at = ?", person.SessionsRevokedAt)
			}
		}
		res, err := q.Where("id = ?", id).Where("subject IS NULL").Exec(ctx)
		if err != nil {
			return mapErr(err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			if found, err := tx.NewSelect().Model((*userRow)(nil)).Where("id = ?", id).Exists(ctx); err != nil {
				return mapErr(err)
			} else if !found {
				return domain.ErrNotFound
			}
			return domain.ErrConflict
		}
		return nil
	})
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

// takePerson moves the friendships of subject's person, if the sync made one, onto account id, deletes the person,
// and returns them (nil without one). Where the account has a friendship with the same person, accepted wins over
// pending.
func takePerson(ctx context.Context, tx bun.Tx, id, issuer, subject string) (*userRow, error) {
	var person userRow
	err := tx.NewSelect().Model(&person).Where("issuer = ? AND subject = ? AND email IS NULL", issuer, subject).Scan(ctx)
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
	_, err = tx.NewDelete().Model((*userRow)(nil)).Where("id = ?", person.ID).Exec(ctx)
	return &person, mapErr(err)
}

func (s *Store) OwedLinks(ctx context.Context, issuer string) ([]domain.User, error) {
	var rows []userRow
	if err := s.db.NewSelect().Model(&rows).Where("issuer = ? AND kipitid_owed = 1 AND email IS NOT NULL", issuer).
		Order("id").Scan(ctx); err != nil {
		return nil, mapErr(err)
	}
	out := make([]domain.User, len(rows))
	for i, r := range rows {
		out[i] = r.domain()
	}
	return out, nil
}

func (s *Store) SettleLink(ctx context.Context, id string) error {
	res, err := s.db.NewUpdate().Model((*userRow)(nil)).Set("kipitid_owed = 0").Where("id = ?", id).Exec(ctx)
	return affected(res, err)
}

func (s *Store) DropCredentials(ctx context.Context, id string) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if _, err := tx.NewUpdate().Model((*userRow)(nil)).Set("password_hash = ''").Where("id = ?", id).Exec(ctx); err != nil {
			return mapErr(err)
		}
		_, err := tx.NewDelete().Model((*passkeyRow)(nil)).Where("user_id = ?", id).Exec(ctx)
		return mapErr(err)
	})
}

func (s *Store) JoinUser(ctx context.Context, id, email string) error {
	res, err := s.db.NewUpdate().Model((*userRow)(nil)).Set("email = ?", email).Where("id = ? AND email IS NULL", id).Exec(ctx)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		if found, err := s.db.NewSelect().Model((*userRow)(nil)).Where("id = ?", id).Exists(ctx); err != nil {
			return mapErr(err)
		} else if !found {
			return domain.ErrNotFound
		}
		return domain.ErrConflict
	}
	return nil
}

// LeaveUser deletes the user, which every table with a user column cascades, and makes them again as kipitid's
// person, with their friendships, in one transaction.
func (s *Store) LeaveUser(ctx context.Context, id string) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		var u userRow
		if err := tx.NewSelect().Model(&u).Where("id = ?", id).Scan(ctx); err != nil {
			return mapErr(err)
		}
		// Those kipitid knows only: with an account made here and never linked, the friendship is the account's.
		var fs []friendshipRow
		if err := tx.NewSelect().Model(&fs).Where("? IN (user_a, user_b)", id).
			Where("(SELECT o.subject FROM users AS o WHERE o.id = CASE WHEN user_a = ? THEN user_b ELSE user_a END) IS NOT NULL", id).
			Scan(ctx); err != nil {
			return mapErr(err)
		}
		if _, err := tx.NewDelete().Model((*userRow)(nil)).Where("id = ?", id).Exec(ctx); err != nil {
			return mapErr(err)
		}
		person := userRow{ID: u.ID, Name: u.Name, Subject: u.Subject, Issuer: u.Issuer, Language: u.Language, Unit: u.Unit,
			Visibility: u.Visibility, CreatedAt: u.CreatedAt, SessionsRevokedAt: u.SessionsRevokedAt, Banned: u.Banned}
		if _, err := tx.NewInsert().Model(&person).Exec(ctx); err != nil {
			return mapErr(err)
		}
		if len(fs) > 0 {
			_, err := tx.NewInsert().Model(&fs).Exec(ctx)
			return mapErr(err)
		}
		return nil
	})
}

func (s *Store) NotJoinedConnections(ctx context.Context, userID string) ([]string, error) {
	var out []string
	err := s.db.NewSelect().TableExpr("friendships AS f").
		Join("JOIN users AS u ON u.id = CASE WHEN f.user_a = ? THEN f.user_b ELSE f.user_a END", userID).
		ColumnExpr("u.id").Where("? IN (f.user_a, f.user_b)", userID).Where("u.email IS NULL").OrderExpr("u.id").Scan(ctx, &out)
	return out, mapErr(err)
}

// DeleteUser removes the account; every table with a user column cascades.
func (s *Store) DeleteUser(ctx context.Context, id string) error {
	res, err := s.db.NewDelete().Model((*userRow)(nil)).Where("id = ?", id).Exec(ctx)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrNotFound
	}
	return nil
}
