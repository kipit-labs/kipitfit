package sqlite

import (
	"context"
	"time"

	"github.com/kipit-labs/kipitid/social"
	"github.com/uptrace/bun"
)

type blockRow struct {
	bun.BaseModel `bun:"table:blocks,alias:b"`

	BlockerID string `bun:"blocker_id,pk"`
	BlockedID string `bun:"blocked_id,pk"`
	CreatedAt time.Time
}

func (s *Store) CreateBlock(ctx context.Context, b social.Block) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error { return createBlock(ctx, tx, b) })
}

func createBlock(ctx context.Context, tx bun.Tx, b social.Block) error {
	ua, ub := pair(b.BlockerID, b.BlockedID)
	if _, err := tx.NewDelete().Model((*friendshipRow)(nil)).Where("user_a = ? AND user_b = ?", ua, ub).Exec(ctx); err != nil {
		return mapErr(err)
	}
	_, err := tx.NewInsert().Model(&blockRow{BlockerID: b.BlockerID, BlockedID: b.BlockedID, CreatedAt: stamp(b.CreatedAt)}).
		On("CONFLICT DO NOTHING").Exec(ctx)
	return mapErr(err)
}

func (s *Store) DeleteBlock(ctx context.Context, blockerID, blockedID string) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error { return deleteBlock(ctx, tx, blockerID, blockedID) })
}

func deleteBlock(ctx context.Context, tx bun.Tx, blockerID, blockedID string) error {
	if err := affected(tx.NewDelete().Model((*blockRow)(nil)).Where("blocker_id = ? AND blocked_id = ?", blockerID, blockedID).Exec(ctx)); err != nil {
		return err
	}
	ua, ub := pair(blockerID, blockedID)
	_, err := tx.NewDelete().Model((*friendshipRow)(nil)).
		Where("user_a = ? AND user_b = ? AND requested_by = ? AND accepted_at IS NULL", ua, ub, blockedID).Exec(ctx)
	return mapErr(err)
}

func (s *Store) BlocksBetween(ctx context.Context, a, b string) (ab, ba bool, err error) {
	var blockers []string
	err = s.db.NewSelect().Model((*blockRow)(nil)).Column("blocker_id").
		Where("(blocker_id = ? AND blocked_id = ?) OR (blocker_id = ? AND blocked_id = ?)", a, b, b, a).Scan(ctx, &blockers)
	for _, id := range blockers {
		ab, ba = ab || id == a, ba || id == b
	}
	return ab, ba, mapErr(err)
}

func (s *Store) ListBlocks(ctx context.Context, blockerID string) ([]social.Person, error) {
	out := []social.Person{}
	err := s.db.NewRaw(`SELECT u.id, u.name, u.picture, u.avatar_id, u.email IS NOT NULL AS joined FROM blocks AS b JOIN users AS u ON u.id = b.blocked_id
		WHERE b.blocker_id = ? ORDER BY b.created_at DESC, u.id`, blockerID).Scan(ctx, &out)
	return out, mapErr(err)
}

// shown keeps the kudos or comments (table alias of) viewer sees: their own, and those of whoever has no block, either
// way round, with viewer or the workout's owner.
func shown(q *bun.SelectQuery, of, viewer string) *bun.SelectQuery {
	return q.Where(`(`+of+`.user_id = ? OR NOT EXISTS (SELECT 1 FROM blocks AS b JOIN workouts AS bw ON bw.id = `+of+`.workout_id
		WHERE (b.blocker_id = `+of+`.user_id AND b.blocked_id IN (?, bw.user_id)) OR (b.blocked_id = `+of+`.user_id AND b.blocker_id IN (?, bw.user_id))))`,
		viewer, viewer, viewer)
}

// takeBlocks gives account id the blocks of person, either way round, before person is deleted. A block wins over a
// friendship the other of the two brought; a request the person blocked sent stays pending, for them alone to see.
func takeBlocks(ctx context.Context, tx bun.Tx, id, person string) error {
	for _, q := range []*bun.RawQuery{
		tx.NewRaw("INSERT OR IGNORE INTO blocks SELECT ?0, blocked_id, created_at FROM blocks WHERE blocker_id = ?1 AND blocked_id != ?0", id, person),
		tx.NewRaw("INSERT OR IGNORE INTO blocks SELECT blocker_id, ?0, created_at FROM blocks WHERE blocked_id = ?1 AND blocker_id != ?0", id, person),
		tx.NewRaw(`DELETE FROM friendships WHERE ? IN (user_a, user_b) AND EXISTS (SELECT 1 FROM blocks AS b
			WHERE b.blocker_id IN (user_a, user_b) AND b.blocked_id IN (user_a, user_b) AND (accepted_at IS NOT NULL OR requested_by = b.blocker_id))`, id),
	} {
		if _, err := q.Exec(ctx); err != nil {
			return mapErr(err)
		}
	}
	return nil
}
