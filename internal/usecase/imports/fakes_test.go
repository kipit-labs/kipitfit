package imports

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/kipit-labs/kipitfit/internal/domain"
	"github.com/kipit-labs/kipitfit/internal/usecase/exercises"
	"github.com/kipit-labs/kipitfit/internal/usecase/records"
	"github.com/kipit-labs/kipitfit/internal/usecase/social"
	"github.com/kipit-labs/kipitfit/internal/usecase/workouts"
)

func ptr[T any](v T) *T { return &v }

// fakeParser hands back a fixed file, recording what it was asked.
type fakeParser struct {
	file domain.WorkoutFile
	unit domain.Unit
	loc  *time.Location
}

func (f *fakeParser) ParseWorkouts(_ []byte, unit domain.Unit, loc *time.Location) (domain.WorkoutFile, error) {
	f.unit, f.loc = unit, loc
	return f.file, nil
}

type fakeMappings struct{ byUser map[string]map[string]string }

func (f *fakeMappings) ImportMappings(_ context.Context, userID string) (map[string]string, error) {
	return f.byUser[userID], nil
}

func (f *fakeMappings) SaveImportMappings(_ context.Context, userID string, byName map[string]string) error {
	if f.byUser[userID] == nil {
		f.byUser[userID] = map[string]string{}
	}
	for k, v := range byName {
		f.byUser[userID][k] = v
	}
	return nil
}

// fakeExercises is the library plus custom exercises made in the test.
type fakeExercises struct {
	domain.ExerciseRepository // List, Get and Create are used
	list                      []domain.Exercise
}

func (f *fakeExercises) ListExercises(_ context.Context, userID string) ([]domain.Exercise, error) {
	var out []domain.Exercise
	for _, e := range f.list {
		if !e.Custom || e.OwnerID == userID {
			out = append(out, e)
		}
	}
	return out, nil
}

func (f *fakeExercises) GetExercise(_ context.Context, id string) (domain.Exercise, error) {
	for _, e := range f.list {
		if e.ID == id {
			return e, nil
		}
	}
	return domain.Exercise{}, domain.ErrNotFound
}

func (f *fakeExercises) CreateExercise(_ context.Context, e domain.Exercise) (domain.Exercise, error) {
	for _, o := range f.list {
		if o.Custom && o.OwnerID == e.OwnerID && strings.EqualFold(o.Name, e.Name) {
			return domain.Exercise{}, domain.ErrConflict
		}
	}
	e.ID, e.Custom = "custom-"+strconv.Itoa(len(f.list)), true
	f.list = append(f.list, e)
	return e, nil
}

// fakeWorkouts keeps saved workouts in order.
type fakeWorkouts struct {
	domain.WorkoutRepository // Put and Since are used
	saved                    []domain.Workout
}

func (f *fakeWorkouts) PutWorkout(_ context.Context, w domain.Workout) (domain.Workout, error) {
	f.saved = append(f.saved, w)
	return w, nil
}

func (f *fakeWorkouts) WorkoutsSince(_ context.Context, userID string, from time.Time) ([]domain.Workout, error) {
	var out []domain.Workout
	for _, w := range f.saved {
		if w.UserID == userID && !w.StartedAt.Before(from) {
			out = append(out, w)
		}
	}
	slices.SortFunc(out, func(a, b domain.Workout) int { return a.StartedAt.Compare(b.StartedAt) })
	return out, nil
}

type env struct {
	*Service
	parser   *fakeParser
	mappings *fakeMappings
	ex       *fakeExercises
	history  *fakeWorkouts
	me       domain.User
}

func newEnv() env {
	ex := &fakeExercises{list: []domain.Exercise{
		{ID: "bench", Name: "Barbell Bench Press", Kind: domain.KindWeightReps},
		{ID: "squat", Name: "Barbell Squat", Kind: domain.KindWeightReps},
		{ID: "pullup", Name: "Pull-up", Kind: domain.KindWeightedBodyweight},
		{ID: "plank", Name: "Plank", Kind: domain.KindDuration},
	}}
	history := &fakeWorkouts{}
	exs := exercises.NewService(ex)
	rec := records.NewService(history, nil, exs)
	wk := workouts.NewService(history, nil, nil, nil, exs, rec, social.NewService(nil, nil, nil), nil)
	parser := &fakeParser{}
	mappings := &fakeMappings{byUser: map[string]map[string]string{}}
	return env{Service: NewService(parser, mappings, history, exs, wk), parser: parser, mappings: mappings, ex: ex,
		history: history, me: domain.User{ID: "me", Unit: domain.UnitKg}}
}
