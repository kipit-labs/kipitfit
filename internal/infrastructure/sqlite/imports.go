package sqlite

import (
	"context"

	"github.com/uptrace/bun"
)

type importMappingRow struct {
	bun.BaseModel `bun:"table:import_mappings"`

	UserID     string `bun:"user_id,pk"`
	Name       string `bun:"name,pk"`
	ExerciseID string
}

func (s *Store) ImportMappings(ctx context.Context, userID string) (map[string]string, error) {
	var rows []importMappingRow
	if err := s.db.NewSelect().Model(&rows).Where("user_id = ?", userID).Scan(ctx); err != nil {
		return nil, mapErr(err)
	}
	out := make(map[string]string, len(rows))
	for _, r := range rows {
		out[r.Name] = r.ExerciseID
	}
	return out, nil
}

func (s *Store) SaveImportMappings(ctx context.Context, userID string, byName map[string]string) error {
	if len(byName) == 0 {
		return nil
	}
	rows := make([]importMappingRow, 0, len(byName))
	for name, id := range byName {
		rows = append(rows, importMappingRow{UserID: userID, Name: name, ExerciseID: id})
	}
	_, err := s.db.NewInsert().Model(&rows).On("CONFLICT (user_id, name) DO UPDATE").Set("exercise_id = EXCLUDED.exercise_id").Exec(ctx)
	return mapErr(err)
}
