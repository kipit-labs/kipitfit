package sqlite

import (
	"context"

	"github.com/uptrace/bun"
)

type exerciseStepRow struct {
	bun.BaseModel `bun:"table:exercise_steps,alias:es"`

	UserID     string `bun:"user_id,pk"`
	ExerciseID string `bun:"exercise_id,pk"`
	StepG      int    `bun:"step_g"`
}

func (s *Store) ExerciseSteps(ctx context.Context, userID string) (map[string]int, error) {
	var rows []exerciseStepRow
	err := s.db.NewSelect().Model(&rows).Where("user_id = ?", userID).Scan(ctx)
	out := make(map[string]int, len(rows))
	for _, r := range rows {
		out[r.ExerciseID] = r.StepG
	}
	return out, mapErr(err)
}

func (s *Store) SetExerciseStep(ctx context.Context, userID, exerciseID string, stepG *int) error {
	row := exerciseStepRow{UserID: userID, ExerciseID: exerciseID}
	if stepG == nil {
		_, err := s.db.NewDelete().Model(&row).WherePK().Exec(ctx)
		return mapErr(err)
	}
	row.StepG = *stepG
	_, err := s.db.NewInsert().Model(&row).On("CONFLICT (user_id, exercise_id) DO UPDATE").Set("step_g = EXCLUDED.step_g").Exec(ctx)
	return mapErr(err)
}
