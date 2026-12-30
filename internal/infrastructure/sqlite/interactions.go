package sqlite

import (
	"context"
	"time"

	"github.com/kipit-labs/kipitid/social"
	"github.com/uptrace/bun"

	"github.com/kipit-labs/kipitfit/internal/ids"
)

type kudosRow struct {
	bun.BaseModel `bun:"table:kudos,alias:k"`

	WorkoutID string `bun:"workout_id,pk"`
	UserID    string `bun:"user_id,pk"`
	CreatedAt time.Time
}

type commentRow struct {
	bun.BaseModel `bun:"table:comments,alias:c"`

	ID        string `bun:"id,pk"`
	WorkoutID string
	UserID    string
	Body      string
	CreatedAt time.Time
	// AuthorName, AuthorPicture and AuthorAvatarID are read with the comment, never written.
	AuthorName     string `bun:"author_name,scanonly"`
	AuthorPicture  string `bun:"author_picture,scanonly"`
	AuthorAvatarID string `bun:"author_avatar_id,scanonly"`
}

func (r commentRow) social() social.Comment {
	return social.Comment{ID: r.ID, ItemID: r.WorkoutID, Author: social.Person{ID: r.UserID, Name: r.AuthorName, Picture: r.AuthorPicture, AvatarID: r.AuthorAvatarID},
		Body: r.Body, CreatedAt: r.CreatedAt}
}

// InteractionCounts are the kudos and comments on workouts.
func (s *Store) InteractionCounts(ctx context.Context, viewerID string, workoutIDs []string) (map[string]social.Counts, error) {
	out := map[string]social.Counts{}
	if len(workoutIDs) == 0 {
		return out, nil
	}
	var kudos []struct {
		WorkoutID string `bun:"workout_id"`
		N         int    `bun:"n"`
		Mine      int    `bun:"mine"`
	}
	err := shown(s.db.NewSelect().Model((*kudosRow)(nil)), "k", viewerID).
		ColumnExpr("workout_id, COUNT(*) AS n, SUM(CASE WHEN user_id = ? THEN 1 ELSE 0 END) AS mine", viewerID).
		Where("workout_id IN (?)", bun.List(workoutIDs)).Group("workout_id").Scan(ctx, &kudos)
	if err != nil {
		return nil, mapErr(err)
	}
	for _, k := range kudos {
		out[k.WorkoutID] = social.Counts{Kudos: k.N, Kudoed: k.Mine > 0}
	}
	var comments []struct {
		WorkoutID string `bun:"workout_id"`
		N         int    `bun:"n"`
	}
	err = shown(s.db.NewSelect().Model((*commentRow)(nil)), "c", viewerID).ColumnExpr("workout_id, COUNT(*) AS n").
		Where("workout_id IN (?)", bun.List(workoutIDs)).Group("workout_id").Scan(ctx, &comments)
	if err != nil {
		return nil, mapErr(err)
	}
	for _, c := range comments {
		i := out[c.WorkoutID]
		i.Comments = c.N
		out[c.WorkoutID] = i
	}
	return out, nil
}

func (s *Store) AddKudos(ctx context.Context, workoutID, userID string, at time.Time) error {
	_, err := s.db.NewInsert().Model(&kudosRow{WorkoutID: workoutID, UserID: userID, CreatedAt: stamp(at)}).On("CONFLICT DO NOTHING").Exec(ctx)
	return mapErr(err)
}

func (s *Store) RemoveKudos(ctx context.Context, workoutID, userID string) error {
	_, err := s.db.NewDelete().Model((*kudosRow)(nil)).Where("workout_id = ? AND user_id = ?", workoutID, userID).Exec(ctx)
	return mapErr(err)
}

// withAuthor reads a comment query with its author's name, picture and avatar id.
func withAuthor(q *bun.SelectQuery) *bun.SelectQuery {
	return q.ColumnExpr("c.*, au.name AS author_name, au.picture AS author_picture, au.avatar_id AS author_avatar_id").Join("JOIN users AS au ON au.id = c.user_id")
}

func (s *Store) ListComments(ctx context.Context, viewerID, workoutID string) ([]social.Comment, error) {
	var rows []commentRow
	if err := shown(withAuthor(s.db.NewSelect().Model(&rows)), "c", viewerID).Where("c.workout_id = ?", workoutID).
		OrderExpr("c.created_at, c.id").Scan(ctx); err != nil {
		return nil, mapErr(err)
	}
	out := make([]social.Comment, len(rows))
	for i, r := range rows {
		out[i] = r.social()
	}
	return out, nil
}

func (s *Store) CreateComment(ctx context.Context, c social.Comment) (social.Comment, error) {
	row := commentRow{ID: ids.New(), WorkoutID: c.ItemID, UserID: c.Author.ID, Body: c.Body, CreatedAt: stamp(c.CreatedAt)}
	if _, err := s.db.NewInsert().Model(&row).Exec(ctx); err != nil {
		return social.Comment{}, mapErr(err)
	}
	return s.GetComment(ctx, c.ItemID, row.ID)
}

func (s *Store) GetComment(ctx context.Context, workoutID, id string) (social.Comment, error) {
	var r commentRow
	if err := withAuthor(s.db.NewSelect().Model(&r)).Where("c.id = ? AND c.workout_id = ?", id, workoutID).Scan(ctx); err != nil {
		return social.Comment{}, mapErr(err)
	}
	return r.social(), nil
}

func (s *Store) DeleteComment(ctx context.Context, id string) error {
	res, err := s.db.NewDelete().Model((*commentRow)(nil)).Where("id = ?", id).Exec(ctx)
	return affected(res, err)
}
