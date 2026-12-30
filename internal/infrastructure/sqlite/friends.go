package sqlite

import (
	"context"
	"time"

	"github.com/kipit-labs/kipitid/social"
	"github.com/uptrace/bun"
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

// stamp is a time as the store keeps it.
func stamp(t time.Time) time.Time { return t.UTC().Truncate(time.Microsecond) }

func (r friendshipRow) social() social.Friendship {
	addressee := r.UserA
	if r.RequestedBy == r.UserA {
		addressee = r.UserB
	}
	return social.Friendship{RequesterID: r.RequestedBy, AddresseeID: addressee, Accepted: r.AcceptedAt != nil, CreatedAt: r.CreatedAt}
}

func (s *Store) GetPerson(ctx context.Context, id string) (social.Person, social.Visibility, error) {
	u, err := s.GetUser(ctx, id)
	return u.Person(), u.Visibility, err
}

func (s *Store) GetFriendship(ctx context.Context, a, b string) (social.Friendship, error) {
	var r friendshipRow
	ua, ub := pair(a, b)
	if err := s.db.NewSelect().Model(&r).Where("user_a = ? AND user_b = ?", ua, ub).Scan(ctx); err != nil {
		return social.Friendship{}, mapErr(err)
	}
	return r.social(), nil
}

func (s *Store) CreateFriendship(ctx context.Context, f social.Friendship) error {
	return createFriendship(ctx, s.db, f)
}

func createFriendship(ctx context.Context, db bun.IDB, f social.Friendship) error {
	ua, ub := pair(f.RequesterID, f.AddresseeID)
	_, err := db.NewInsert().Model(&friendshipRow{UserA: ua, UserB: ub, RequestedBy: f.RequesterID, CreatedAt: stamp(f.CreatedAt)}).Exec(ctx)
	return mapErr(err)
}

func (s *Store) AcceptFriendship(ctx context.Context, requesterID, addresseeID string, at time.Time) error {
	return acceptFriendship(ctx, s.db, requesterID, addresseeID, at)
}

func acceptFriendship(ctx context.Context, db bun.IDB, requesterID, addresseeID string, at time.Time) error {
	ua, ub := pair(requesterID, addresseeID)
	res, err := db.NewUpdate().Model((*friendshipRow)(nil)).Set("accepted_at = ?", stamp(at)).
		Where("user_a = ? AND user_b = ? AND requested_by = ? AND accepted_at IS NULL", ua, ub, requesterID).Exec(ctx)
	return affected(res, err)
}

func (s *Store) DeleteFriendship(ctx context.Context, a, b string) error {
	return deleteFriendship(ctx, s.db, a, b)
}

func deleteFriendship(ctx context.Context, db bun.IDB, a, b string) error {
	ua, ub := pair(a, b)
	res, err := db.NewDelete().Model((*friendshipRow)(nil)).Where("user_a = ? AND user_b = ?", ua, ub).Exec(ctx)
	return affected(res, err)
}

func (s *Store) ListConnections(ctx context.Context, userID string) ([]social.Connection, error) {
	var rows []struct {
		friendshipRow
		ID       string `bun:"id"`
		Name     string `bun:"name"`
		Joined   bool   `bun:"joined"`
		Picture  string `bun:"picture"`
		AvatarID string `bun:"avatar_id"`
	}
	err := s.db.NewSelect().TableExpr("friendships AS f").
		Join("JOIN users AS u ON u.id = CASE WHEN f.user_a = ? THEN f.user_b ELSE f.user_a END", userID).
		ColumnExpr("f.*, u.id, u.name, u.picture, u.avatar_id, u.email IS NOT NULL AS joined").
		Where("? IN (f.user_a, f.user_b)", userID).
		// Not the requests of people they blocked.
		Where("f.accepted_at IS NOT NULL OR NOT EXISTS (SELECT 1 FROM blocks AS b WHERE b.blocker_id = ? AND b.blocked_id = f.requested_by)", userID).
		OrderExpr("COALESCE(f.accepted_at, f.created_at) DESC, u.id").Scan(ctx, &rows)
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]social.Connection, len(rows))
	for i, r := range rows {
		c := social.Connection{Person: social.Person{ID: r.ID, Name: r.Name, Joined: &rows[i].Joined, Picture: r.Picture, AvatarID: r.AvatarID}, Relation: r.social().RelationFor(userID), Since: r.CreatedAt}
		if r.AcceptedAt != nil {
			c.Since = *r.AcceptedAt
		}
		out[i] = c
	}
	return out, nil
}
