package sqlite

import (
	"context"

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

func (s *Store) LinkSubject(ctx context.Context, id, issuer, subject string) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		res, err := tx.NewUpdate().Model((*userRow)(nil)).Set("issuer = ?", issuer).Set("subject = ?", subject).
			Set("password_hash = ''").Where("id = ?", id).Where("subject IS NULL").Exec(ctx)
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
		_, err = tx.NewDelete().Model((*passkeyRow)(nil)).Where("user_id = ?", id).Exec(ctx)
		return mapErr(err)
	})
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
