package sqlite

import (
	"context"
	"time"

	"github.com/uptrace/bun"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

// friendshipRow is one per pair, the lower id first.
type friendshipRow struct {
	bun.BaseModel `bun:"table:friendships,alias:f"`

	UserA       string `bun:"user_a,pk"`
	UserB       string `bun:"user_b,pk"`
	RequestedBy string
	CreatedAt   time.Time
	AcceptedAt  *time.Time
}

func pair(a, b string) (string, string) {
	if a < b {
		return a, b
	}
	return b, a
}

func (r friendshipRow) domain() domain.Friendship {
	addressee := r.UserA
	if r.RequestedBy == r.UserA {
		addressee = r.UserB
	}
	return domain.Friendship{RequesterID: r.RequestedBy, AddresseeID: addressee, Accepted: r.AcceptedAt != nil, CreatedAt: r.CreatedAt}
}

func (s *Store) GetFriendship(ctx context.Context, a, b string) (domain.Friendship, error) {
	var r friendshipRow
	ua, ub := pair(a, b)
	if err := s.db.NewSelect().Model(&r).Where("user_a = ? AND user_b = ?", ua, ub).Scan(ctx); err != nil {
		return domain.Friendship{}, mapErr(err)
	}
	return r.domain(), nil
}

func (s *Store) CreateFriendship(ctx context.Context, f domain.Friendship) error {
	ua, ub := pair(f.RequesterID, f.AddresseeID)
	_, err := s.db.NewInsert().Model(&friendshipRow{UserA: ua, UserB: ub, RequestedBy: f.RequesterID, CreatedAt: now()}).Exec(ctx)
	return mapErr(err)
}

func (s *Store) AcceptFriendship(ctx context.Context, requesterID, addresseeID string) error {
	ua, ub := pair(requesterID, addresseeID)
	res, err := s.db.NewUpdate().Model((*friendshipRow)(nil)).Set("accepted_at = ?", now()).
		Where("user_a = ? AND user_b = ? AND requested_by = ? AND accepted_at IS NULL", ua, ub, requesterID).Exec(ctx)
	return affected(res, err)
}

func (s *Store) DeleteFriendship(ctx context.Context, a, b string) error {
	ua, ub := pair(a, b)
	res, err := s.db.NewDelete().Model((*friendshipRow)(nil)).Where("user_a = ? AND user_b = ?", ua, ub).Exec(ctx)
	return affected(res, err)
}

func (s *Store) ListConnections(ctx context.Context, userID string) ([]domain.Connection, error) {
	var rows []struct {
		friendshipRow
		ID   string `bun:"id"`
		Name string `bun:"name"`
	}
	err := s.db.NewSelect().TableExpr("friendships AS f").
		Join("JOIN users AS u ON u.id = CASE WHEN f.user_a = ? THEN f.user_b ELSE f.user_a END", userID).
		ColumnExpr("f.*, u.id, u.name").
		Where("? IN (f.user_a, f.user_b)", userID).
		OrderExpr("u.name, u.id").Scan(ctx, &rows)
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]domain.Connection, len(rows))
	for i, r := range rows {
		c := domain.Connection{User: domain.Person{ID: r.ID, Name: r.Name}, Relation: r.domain().RelationFor(userID), Since: r.CreatedAt}
		if r.AcceptedAt != nil {
			c.Since = *r.AcceptedAt
		}
		out[i] = c
	}
	return out, nil
}
