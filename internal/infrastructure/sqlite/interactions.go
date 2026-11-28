package sqlite

import (
	"context"
	"time"

	"github.com/uptrace/bun"

	"github.com/kipit-labs/kipitfit/internal/domain"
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
	// AuthorName is read with the comment, never written.
	AuthorName string `bun:"author_name,scanonly"`
}

func (r commentRow) domain() domain.Comment {
	return domain.Comment{ID: r.ID, WorkoutID: r.WorkoutID, UserID: r.UserID, Author: domain.Person{ID: r.UserID, Name: r.AuthorName},
		Body: r.Body, CreatedAt: r.CreatedAt}
}

func (s *Store) Interactions(ctx context.Context, viewerID string, workoutIDs []string) (map[string]domain.Interactions, error) {
	out := map[string]domain.Interactions{}
	if len(workoutIDs) == 0 {
		return out, nil
	}
	var kudos []struct {
		WorkoutID string `bun:"workout_id"`
		N         int    `bun:"n"`
		Mine      int    `bun:"mine"`
	}
	err := s.db.NewSelect().Model((*kudosRow)(nil)).ColumnExpr("workout_id, COUNT(*) AS n, SUM(CASE WHEN user_id = ? THEN 1 ELSE 0 END) AS mine", viewerID).
		Where("workout_id IN (?)", bun.List(workoutIDs)).Group("workout_id").Scan(ctx, &kudos)
	if err != nil {
		return nil, mapErr(err)
	}
	for _, k := range kudos {
		out[k.WorkoutID] = domain.Interactions{Kudos: k.N, Kudoed: k.Mine > 0}
	}
	var comments []struct {
		WorkoutID string `bun:"workout_id"`
		N         int    `bun:"n"`
	}
	err = s.db.NewSelect().Model((*commentRow)(nil)).ColumnExpr("workout_id, COUNT(*) AS n").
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

func (s *Store) AddKudos(ctx context.Context, workoutID, userID string) error {
	_, err := s.db.NewInsert().Model(&kudosRow{WorkoutID: workoutID, UserID: userID, CreatedAt: now()}).On("CONFLICT DO NOTHING").Exec(ctx)
	return mapErr(err)
}

func (s *Store) RemoveKudos(ctx context.Context, workoutID, userID string) error {
	_, err := s.db.NewDelete().Model((*kudosRow)(nil)).Where("workout_id = ? AND user_id = ?", workoutID, userID).Exec(ctx)
	return mapErr(err)
}

// withAuthor reads a comment query with its author's name.
func withAuthor(q *bun.SelectQuery) *bun.SelectQuery {
	return q.ColumnExpr("c.*").ColumnExpr("(SELECT u.name FROM users AS u WHERE u.id = c.user_id) AS author_name")
}

func (s *Store) ListComments(ctx context.Context, workoutID string) ([]domain.Comment, error) {
	var rows []commentRow
	if err := withAuthor(s.db.NewSelect().Model(&rows)).Where("c.workout_id = ?", workoutID).OrderExpr("c.created_at, c.id").Scan(ctx); err != nil {
		return nil, mapErr(err)
	}
	out := make([]domain.Comment, len(rows))
	for i, r := range rows {
		out[i] = r.domain()
	}
	return out, nil
}

func (s *Store) CreateComment(ctx context.Context, c domain.Comment) (domain.Comment, error) {
	row := commentRow{ID: ids.New(), WorkoutID: c.WorkoutID, UserID: c.UserID, Body: c.Body, CreatedAt: now()}
	if _, err := s.db.NewInsert().Model(&row).Exec(ctx); err != nil {
		return domain.Comment{}, mapErr(err)
	}
	return s.GetComment(ctx, c.WorkoutID, row.ID)
}

func (s *Store) GetComment(ctx context.Context, workoutID, id string) (domain.Comment, error) {
	var r commentRow
	if err := withAuthor(s.db.NewSelect().Model(&r)).Where("c.id = ? AND c.workout_id = ?", id, workoutID).Scan(ctx); err != nil {
		return domain.Comment{}, mapErr(err)
	}
	return r.domain(), nil
}

func (s *Store) DeleteComment(ctx context.Context, id string) error {
	res, err := s.db.NewDelete().Model((*commentRow)(nil)).Where("id = ?", id).Exec(ctx)
	return affected(res, err)
}
