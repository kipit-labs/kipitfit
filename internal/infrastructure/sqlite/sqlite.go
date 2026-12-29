// Package sqlite implements the domain repositories on SQLite (modernc.org/sqlite, no CGO).
package sqlite

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"time"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/kipit-labs/kipitid/social"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/sqlitedialect"
	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"github.com/kipit-labs/kipitfit/internal/domain"
	"github.com/kipit-labs/kipitfit/internal/ids"
)

//go:embed migrations/*.sql
var migrations embed.FS

type Store struct {
	db *bun.DB
}

var (
	_ domain.UserRepository          = (*Store)(nil)
	_ accounts.Repo[domain.User]     = (*Store)(nil)
	_ domain.ExerciseRepository      = (*Store)(nil)
	_ domain.LibraryRepository       = (*Store)(nil)
	_ domain.RoutineRepository       = (*Store)(nil)
	_ domain.ProgramRepository       = (*Store)(nil)
	_ domain.WorkoutRepository       = (*Store)(nil)
	_ social.Repo                    = (*Store)(nil)
	_ social.InteractionRepo         = (*Store)(nil)
	_ domain.MeasurementRepository   = (*Store)(nil)
	_ domain.ImportMappingRepository = (*Store)(nil)
	_ domain.PushRepository          = (*Store)(nil)
	_ domain.SettingRepository       = (*Store)(nil)
)

// Open opens (or creates) the database at path and applies pending migrations.
func Open(ctx context.Context, path string) (*Store, error) {
	sub, err := fs.Sub(migrations, "migrations")
	if err != nil {
		return nil, err
	}
	sqldb, err := openDB(ctx, path, sub)
	if err != nil {
		return nil, err
	}
	return &Store{db: bun.NewDB(sqldb, sqlitedialect.New())}, nil
}

func (s *Store) Close() error { return s.db.Close() }

const (
	libraryVersionKey = "exercise_library_version"
	libraryPackKey    = "exercise_library_pack"
)

func (s *Store) SyncLibrary(ctx context.Context, version string, exs []domain.Exercise) (bool, error) {
	wrote := false
	err := s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		var current string
		err := tx.NewSelect().Table("meta").Column("value").Where("key = ?", libraryVersionKey).Scan(ctx, &current)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if current == version {
			return nil
		}
		rows := make([]exerciseRow, len(exs))
		t := now()
		for i, e := range exs {
			e.ID, e.OwnerID, e.CreatedAt, e.UpdatedAt = ids.New(), "", t, t
			rows[i] = newExerciseRow(e)
		}
		// An existing slug keeps its id (workouts will point at it) and gets the new fields.
		_, err = tx.NewInsert().Model(&rows).
			On("CONFLICT (slug) DO UPDATE").
			Set("name = EXCLUDED.name, name_fr = EXCLUDED.name_fr, kind = EXCLUDED.kind, category = EXCLUDED.category, equipment = EXCLUDED.equipment").
			Set("primary_muscles = EXCLUDED.primary_muscles, secondary_muscles = EXCLUDED.secondary_muscles").
			Set("force = EXCLUDED.force, level = EXCLUDED.level, mechanic = EXCLUDED.mechanic").
			Set("instructions = EXCLUDED.instructions, updated_at = EXCLUDED.updated_at").
			Exec(ctx)
		if err != nil {
			return mapErr(err)
		}
		_, err = tx.ExecContext(ctx, "INSERT INTO meta (key, value) VALUES (?, ?) ON CONFLICT (key) DO UPDATE SET value = excluded.value",
			libraryVersionKey, version)
		wrote = err == nil
		return err
	})
	return wrote, err
}

func (s *Store) ListExercises(ctx context.Context, ownerID string) ([]domain.Exercise, error) {
	var rows []exerciseRow
	err := s.db.NewSelect().Model(&rows).ExcludeColumn("instructions", "force", "level", "mechanic").
		Where("owner_id IS NULL OR owner_id = ?", ownerID).Where("archived_at IS NULL").
		OrderExpr("name COLLATE NOCASE").Scan(ctx)
	exs := make([]domain.Exercise, len(rows))
	for i, r := range rows {
		exs[i] = r.domain()
	}
	return exs, mapErr(err)
}

func (s *Store) GetExercise(ctx context.Context, id string) (domain.Exercise, error) {
	var r exerciseRow
	if err := s.db.NewSelect().Model(&r).Where("id = ?", id).Scan(ctx); err != nil {
		return domain.Exercise{}, mapErr(err)
	}
	return r.domain(), nil
}

func (s *Store) CreateExercise(ctx context.Context, e domain.Exercise) (domain.Exercise, error) {
	e.ID, e.Slug = ids.New(), ""
	e.CreatedAt = now()
	e.UpdatedAt = e.CreatedAt
	row := newExerciseRow(e)
	if _, err := s.db.NewInsert().Model(&row).Exec(ctx); err != nil {
		return domain.Exercise{}, mapErr(err)
	}
	return row.domain(), nil
}

func (s *Store) UpdateExercise(ctx context.Context, e domain.Exercise) (domain.Exercise, error) {
	e.UpdatedAt = now()
	row := newExerciseRow(e)
	res, err := s.db.NewUpdate().Model(&row).
		Column("name", "kind", "category", "equipment", "primary_muscles", "secondary_muscles", "updated_at").
		WherePK().Exec(ctx)
	if err != nil {
		return domain.Exercise{}, mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.Exercise{}, domain.ErrNotFound
	}
	e = row.domain()
	return e, nil
}

func (s *Store) DeleteExercise(ctx context.Context, id string) error {
	return s.db.RunInTx(ctx, nil, func(ctx context.Context, tx bun.Tx) error {
		var used bool
		err := tx.QueryRowContext(ctx, "SELECT EXISTS (SELECT 1 FROM routine_exercises WHERE exercise_id = ?) "+
			"OR EXISTS (SELECT 1 FROM workout_exercises WHERE exercise_id = ?)", id, id).Scan(&used)
		if err != nil {
			return err
		}
		var res sql.Result
		if used {
			// Archiving twice keeps the first date.
			res, err = tx.NewUpdate().Model((*exerciseRow)(nil)).Where("id = ?", id).
				Set("archived_at = COALESCE(archived_at, ?)", now()).Exec(ctx)
		} else {
			res, err = tx.NewDelete().Model((*exerciseRow)(nil)).Where("id = ?", id).Exec(ctx)
		}
		return affected(res, err)
	})
}

func now() time.Time {
	return time.Now().UTC().Truncate(time.Microsecond)
}

// tsp is stamp for a time that may be unset.
func tsp(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	v := stamp(*t)
	return &v
}

func mapErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, sql.ErrNoRows) {
		return domain.ErrNotFound
	}
	var se *sqlite.Error
	if errors.As(err, &se) {
		switch se.Code() {
		case sqlite3.SQLITE_CONSTRAINT_UNIQUE, sqlite3.SQLITE_CONSTRAINT_PRIMARYKEY:
			return fmt.Errorf("%w: %w", domain.ErrConflict, err)
		}
	}
	return err
}
