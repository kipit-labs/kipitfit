package sqlite

import (
	"context"
	"time"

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
