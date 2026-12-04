package routines

import (
	"context"
	"testing"

	"github.com/kipit-labs/kipitid/accounts"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

// A workout becomes a routine: its exercises in order, their supersets and notes, each set a target; a friend's
// custom exercise becomes one of mine (the same one, saved twice), or mine of the same name.
func TestFromWorkout(t *testing.T) {
	ctx := context.Background()
	c, ex, store, lift, plank := newService()
	me := domain.User{Account: accounts.Account{ID: "me"}}
	sled := domain.Exercise{ID: "sled", OwnerID: "friend", Custom: true, Name: "Sled Push", Kind: domain.KindWeightReps, Category: "strongman",
		Equipment: "other", PrimaryMuscles: []string{"quadriceps"}, SecondaryMuscles: []string{"glutes"}}
	theirs := domain.Exercise{ID: "their-landmine", OwnerID: "friend", Custom: true, Name: "landmine press", Kind: domain.KindWeightReps}
	store.byID[sled.ID], store.byID[theirs.ID] = sled, theirs
	mine, err := ex.CreateExercise(ctx, me, exInput("Landmine Press", domain.KindRepsOnly))
	if err != nil {
		t.Fatal(err)
	}
	rpe := domain.Tenths(85)
	w := domain.Workout{ID: "w", UserID: "friend", Title: "Legs & press", Exercises: []domain.WorkoutExercise{
		{ExerciseID: lift.ID, Exercise: &lift, Superset: "A", Notes: "pause", Sets: []domain.WorkoutSet{
			{Type: domain.SetWarmup, WeightG: ptr(20000), Reps: ptr(10)},
			{Type: domain.SetNormal, WeightG: ptr(60000), Reps: ptr(8), RPE: &rpe},
		}},
		{ExerciseID: plank.ID, Exercise: &plank, Superset: "A", Sets: []domain.WorkoutSet{{Type: domain.SetNormal, DurationS: ptr(60)}}},
		{ExerciseID: sled.ID, Exercise: &sled, Sets: []domain.WorkoutSet{{Type: domain.SetNormal, WeightG: ptr(100000), Reps: ptr(20)}}},
		{ExerciseID: theirs.ID, Exercise: &theirs, Sets: []domain.WorkoutSet{{Type: domain.SetFailure, WeightG: ptr(30000), Reps: ptr(12)}}},
	}}

	r, err := c.fromWorkout(ctx, me, w, "")
	if err != nil {
		t.Fatal(err)
	}
	if r.Name != "Legs & press" || r.UserID != me.ID || len(r.Exercises) != 4 {
		t.Fatalf("routine = %+v", r)
	}
	bench := r.Exercises[0]
	if bench.ExerciseID != lift.ID || bench.Superset != "A" || bench.Notes != "pause" || len(bench.Sets) != 2 ||
		bench.Sets[0].Type != domain.SetWarmup || *bench.Sets[1].WeightG != 60000 || *bench.Sets[1].RepsMin != 8 || *bench.Sets[1].RepsMax != 8 {
		t.Errorf("bench = %+v", bench)
	}
	if p := r.Exercises[1]; p.ExerciseID != plank.ID || *p.Sets[0].DurationS != 60 || p.Sets[0].WeightG != nil {
		t.Errorf("plank = %+v", p)
	}
	copied := r.Exercises[2].Exercise
	if copied == nil || copied.ID == sled.ID || copied.Name != "Sled Push" || !copied.Custom || copied.Kind != domain.KindWeightReps ||
		copied.Category != "strongman" || copied.Equipment != "other" || copied.SecondaryMuscles[0] != "glutes" {
		t.Errorf("sled copied as %+v", copied)
	}
	// Mine of that name, a reps-only one: the weight target goes.
	if l := r.Exercises[3]; l.ExerciseID != mine.ID || l.Sets[0].WeightG != nil || *l.Sets[0].RepsMin != 12 || l.Sets[0].Type != domain.SetFailure {
		t.Errorf("landmine = %+v", l)
	}

	again, err := c.fromWorkout(ctx, me, w, "  Copy ")
	if err != nil || again.Name != "Copy" || again.Exercises[2].ExerciseID != copied.ID {
		t.Errorf("second save: %+v, %v", again, err)
	}
}
