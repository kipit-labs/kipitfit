package workouts

import (
	"context"
	"testing"
	"time"

	"github.com/kipit-labs/kipitfit/internal/domain"
	"github.com/kipit-labs/kipitfit/internal/ids"
)

func TestRecent(t *testing.T) {
	ctx := context.Background()
	c := newEnv()
	lift, plank := c.byKind[domain.KindWeightReps], c.byKind[domain.KindDuration]
	c.routines.byID["push"] = domain.Routine{ID: "push", UserID: c.me.ID, Name: "Push", Exercises: []domain.RoutineExercise{{ExerciseID: lift.ID}, {ExerciseID: lift.ID}}}
	c.store.steps[plank.ID] = 2000

	// Never done: in the answer all the same, the exercise out of any routine for its step only.
	got, err := c.Recent(ctx, c.me)
	if err != nil || len(got) != 2 || got[lift.ID].StepG != nil || got[lift.ID].Sessions == nil || *got[plank.ID].StepG != 2000 {
		t.Fatalf("before any workout = %+v, %v", got, err)
	}

	set := func(g int) []domain.WorkoutSet {
		return []domain.WorkoutSet{{Type: domain.SetWarmup, WeightG: ptr(20_000), Reps: ptr(5)}, {Type: domain.SetNormal, WeightG: ptr(g), Reps: ptr(5)}}
	}
	start := time.Date(2026, 1, 1, 8, 0, 0, 0, time.UTC)
	for i := range recentSessions + 1 {
		w := domain.Workout{Title: "Push", StartedAt: start.AddDate(0, 0, i), EndedAt: start.AddDate(0, 0, i),
			Exercises: []domain.WorkoutExercise{{ExerciseID: lift.ID, Sets: set(60_000 + i)}}}
		if i == recentSessions {
			w.RoutineID = "push"
			w.Exercises = append(w.Exercises, domain.WorkoutExercise{ExerciseID: plank.ID, Sets: []domain.WorkoutSet{{Type: domain.SetNormal, DurationS: ptr(60)}}},
				domain.WorkoutExercise{ExerciseID: lift.ID, Sets: set(40_000)})
		}
		if _, err := c.PutWorkout(ctx, c.me, ids.New(), w); err != nil {
			t.Fatal(err)
		}
	}
	got, err = c.Recent(ctx, c.me)
	if err != nil || len(got[lift.ID].Sessions) != recentSessions || len(got[plank.ID].Sessions) != 0 {
		t.Fatalf("recent = %+v, %v", got, err)
	}
	newest, next := got[lift.ID].Sessions[0], got[lift.ID].Sessions[1]
	if newest.RoutineID != "push" || len(newest.Times) != 2 || len(newest.Times[0]) != 2 || *newest.Times[0][1].WeightG != 60_006 || *newest.Times[1][1].WeightG != 40_000 {
		t.Errorf("newest session = %+v", newest)
	}
	if next.RoutineID != "" || len(next.Times) != 1 || *next.Times[0][1].WeightG != 60_005 {
		t.Errorf("the one before = %+v", next)
	}
	if theirs, err := c.Recent(ctx, c.stranger); err != nil || theirs[lift.ID] != nil {
		t.Errorf("a stranger's = %+v, %v", theirs, err)
	}
}
