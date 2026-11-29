package sqlite

import (
	"context"
	"time"

	"github.com/uptrace/bun"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

func (s *Store) ListSessions(ctx context.Context, userID string) ([]domain.Session, error) {
	var rows []sessionRow
	err := s.db.NewSelect().Model(&rows).Where("user_id = ?", userID).Where("expires_at > ?", now()).
		OrderExpr("last_seen_at IS NULL, last_seen_at DESC, created_at DESC").Scan(ctx)
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]domain.Session, len(rows))
	for i, r := range rows {
		out[i] = r.domain()
	}
	return out, nil
}

func (s *Store) TouchSession(ctx context.Context, tokenHash, userAgent string, at time.Time) error {
	q := s.db.NewUpdate().Model((*sessionRow)(nil)).Set("last_seen_at = ?", at.UTC().Truncate(time.Microsecond)).
		Where("token_hash = ?", tokenHash)
	if userAgent != "" {
		q = q.Set("user_agent = ?", userAgent)
	}
	_, err := q.Exec(ctx)
	return mapErr(err)
}

func (s *Store) DeleteUserSession(ctx context.Context, userID, tokenHash string) error {
	_, err := s.db.NewDelete().Model((*sessionRow)(nil)).Where("user_id = ?", userID).Where("token_hash = ?", tokenHash).Exec(ctx)
	return mapErr(err)
}

func (s *Store) DeleteOtherSessions(ctx context.Context, userID, keep string) error {
	_, err := s.db.NewDelete().Model((*sessionRow)(nil)).Where("user_id = ?", userID).Where("token_hash != ?", keep).Exec(ctx)
	return mapErr(err)
}

type resetRow struct {
	bun.BaseModel `bun:"table:password_resets"`

	TokenHash string `bun:"token_hash,pk"`
	UserID    string
	CreatedAt time.Time
	ExpiresAt time.Time
}

func (s *Store) CreatePasswordReset(ctx context.Context, r domain.PasswordReset) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		if _, err := tx.NewDelete().Model((*resetRow)(nil)).Where("user_id = ? OR expires_at <= ?", r.UserID, now()).Exec(ctx); err != nil {
			return mapErr(err)
		}
		row := resetRow{TokenHash: r.TokenHash, UserID: r.UserID, CreatedAt: now(), ExpiresAt: r.ExpiresAt.UTC().Truncate(time.Microsecond)}
		_, err := tx.NewInsert().Model(&row).Exec(ctx)
		return mapErr(err)
	})
}

func (s *Store) TakePasswordReset(ctx context.Context, tokenHash string) (string, error) {
	var r resetRow
	err := s.db.NewDelete().Model(&r).Where("token_hash = ?", tokenHash).Returning("user_id, expires_at").Scan(ctx)
	if err != nil {
		return "", mapErr(err)
	}
	if !r.ExpiresAt.After(now()) {
		return "", domain.ErrNotFound
	}
	return r.UserID, nil
}

func (s *Store) SetPassword(ctx context.Context, userID, hash string) error {
	res, err := s.db.NewUpdate().Model((*userRow)(nil)).Set("password_hash = ?", hash).Where("id = ?", userID).Exec(ctx)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrNotFound
	}
	return nil
}
