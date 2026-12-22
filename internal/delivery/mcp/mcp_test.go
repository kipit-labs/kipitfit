package mcp

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/kipit-labs/kipitid/social"

	"github.com/kipit-labs/kipitfit/internal/domain"
	"github.com/kipit-labs/kipitfit/internal/infrastructure/sqlite"
	"github.com/kipit-labs/kipitfit/internal/usecase/exercises"
	"github.com/kipit-labs/kipitfit/internal/usecase/measurements"
	"github.com/kipit-labs/kipitfit/internal/usecase/records"
	"github.com/kipit-labs/kipitfit/internal/usecase/routines"
	"github.com/kipit-labs/kipitfit/internal/usecase/workouts"
)

// An agent reads what it can act on; what failed inside is logged, and never told.
func TestExplain(t *testing.T) {
	gone, cancel := context.WithCancel(context.Background())
	cancel()
	for name, tt := range map[string]struct {
		ctx    context.Context
		err    error
		want   string
		logged bool
	}{
		"an input":       {err: missing(domain.ErrNotFound, noRoutine), want: string(noRoutine)},
		"a coded error":  {err: fmt.Errorf("add: %w", domain.ErrMeasureValue), want: domain.ErrMeasureValue.Msg},
		"the agent left": {ctx: gone, err: errors.New("interrupted"), want: context.Canceled.Error()},
		"a failure":      {err: errors.New("disk /data is full"), want: "kipitfit failed: try again later", logged: true},
	} {
		t.Run(name, func(t *testing.T) {
			var log bytes.Buffer
			ctx := tt.ctx
			if ctx == nil {
				ctx = context.Background()
			}
			got := (&tools{log: slog.New(slog.NewTextHandler(&log, nil))}).explain(ctx, "add_measurement", tt.err)
			if got.Error() != tt.want || strings.Contains(log.String(), tt.err.Error()) != tt.logged {
				t.Errorf("told %q, logged %q", got, log.String())
			}
		})
	}
}

// Each page starts after the one before, and the last has no next.
func TestPageOf(t *testing.T) {
	list, id := []string{"d", "c", "b", "a"}, func(s string) string { return s }
	for _, tt := range []struct {
		after string
		size  int
		want  string
	}{
		{"", 3, "[d c b] b"}, {"b", 3, "[a] "}, {"", 4, "[d c b a] "}, {"a", 3, "[] "},
	} {
		page, next, err := pageOf(list, id, tt.after, tt.size)
		if got := fmt.Sprint(page, " ", next); err != nil || strings.Join(strings.Fields(got), " ") != strings.TrimSpace(tt.want) {
			t.Errorf("after %q by %d: %q, %v", tt.after, tt.size, got, err)
		}
	}
}

// Whatever a set of each kind records is read in the unit named beside it.
func TestValueOf(t *testing.T) {
	for _, k := range []domain.Kind{domain.KindWeightReps, domain.KindRepsOnly, domain.KindDuration, domain.KindDistanceDuration} {
		for _, rk := range records.RecordKinds(k) {
			v, unit := valueOf(rk, 2000)
			weight := slices.Contains([]records.RecordKind{records.RecordE1RM, records.RecordWeight, records.RecordSetVolume, records.RecordSessionVolume}, rk)
			if (unit == "kg") != weight || (v == 2) != weight || unit == "" {
				t.Errorf("%s of 2000: %v %s", rk, v, unit)
			}
		}
	}
}

// newTools are the tools over a new database at path, with its one person.
func newTools(t *testing.T) (tl *tools, me domain.User, path string) {
	t.Helper()
	path = filepath.Join(t.TempDir(), "kipitfit.db")
	st, err := sqlite.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	me, err = st.CreateUser(t.Context(), domain.User{Account: accounts.Account{Email: "ana@kipitfit.test", Name: "Ana", PasswordHash: "h"},
		Unit: domain.UnitKg, Visibility: social.VisibilityFriends})
	if err != nil {
		t.Fatal(err)
	}
	ex := exercises.NewService(st)
	rec := records.NewService(st, st, ex)
	soc := social.NewService(st, nil)
	wk := workouts.NewService(st, st, st, nil, ex, rec, soc, social.NewInteractions(soc, st))
	return &tools{Services: Services{Exercises: ex, Measurements: measurements.NewService(st), Records: rec, Routines: routines.NewService(st, ex, wk), Workouts: wk},
		log: slog.New(slog.DiscardHandler)}, me, path
}

// With a table gone, every tool that needs it fails rather than answer part of the truth.
func TestToolsStorageDown(t *testing.T) {
	ctx := context.Background()
	for table, calls := range map[string]map[string]func(tl *tools, me domain.User, exercise string) error{
		"workouts": {
			"list_workouts": func(tl *tools, me domain.User, _ string) error {
				_, err := tl.listWorkouts(ctx, me, pageIn{})
				return err
			},
			"get_exercise_progress": func(tl *tools, me domain.User, id string) error {
				_, err := tl.progress(ctx, me, progressIn{ID: id})
				return err
			},
		},
		"exercises": {
			"search_exercises": func(tl *tools, me domain.User, _ string) error {
				_, err := tl.searchExercises(ctx, me, searchIn{})
				return err
			},
		},
		"routines": {
			"list_routines": func(tl *tools, me domain.User, _ string) error {
				_, err := tl.listRoutines(ctx, me, struct{}{})
				return err
			},
			"create_routine": func(tl *tools, me domain.User, _ string) error {
				_, err := tl.createRoutine(ctx, me, createRoutineIn{Name: "Legs"})
				return err
			},
		},
		"measurements": {
			"list_measurements": func(tl *tools, me domain.User, _ string) error {
				_, err := tl.listMeasurements(ctx, me, measurementsIn{})
				return err
			},
			"add_measurement": func(tl *tools, me domain.User, _ string) error {
				_, err := tl.addMeasurement(ctx, me, addMeasurementIn{Kind: domain.MeasureWeight, Value: 80, Date: "2026-11-02"})
				return err
			},
		},
	} {
		t.Run(table, func(t *testing.T) {
			tl, me, path := newTools(t)
			name, kind, muscles := "Sled", domain.KindWeightReps, []string{"glutes"}
			e, err := tl.Exercises.CreateExercise(ctx, me, exercises.ExerciseInput{Name: &name, Kind: &kind, PrimaryMuscles: &muscles})
			if err != nil {
				t.Fatal(err)
			}
			for tool, call := range calls {
				if err := call(tl, me, e.ID); err != nil {
					t.Fatalf("%s: %v", tool, err)
				}
			}
			dropTable(t, path, table)
			for tool, call := range calls {
				if err := call(tl, me, e.ID); err == nil {
					t.Errorf("%s answers without %s", tool, table)
				}
			}
		})
	}
}

// dropTable breaks the database from outside, as no code of the app does.
func dropTable(t *testing.T, path, table string) {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.ExecContext(t.Context(), "PRAGMA foreign_keys = OFF; ALTER TABLE "+table+" RENAME TO gone"); err != nil {
		t.Fatal(err)
	}
}
