package sqlite

import (
	"context"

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
	res, err := s.db.NewUpdate().Model((*userRow)(nil)).Set("issuer = ?", issuer).Set("subject = ?", subject).
		Where("id = ?", id).Where("subject IS NULL").Exec(ctx)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		if _, err := s.GetUser(ctx, id); err != nil {
			return err
		}
		return domain.ErrConflict
	}
	return nil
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
