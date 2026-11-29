package main

import (
	"net/http"
	"testing"
	"time"

	"github.com/kipit-labs/kipitfit/internal/ids"
)

// Bo likes Ana's workout and saves it as a routine of his: her custom exercise becomes his, once, and stays his when
// she deletes hers. He trains it, and she can't touch his copy.
func TestJourneyWorkoutToRoutine(t *testing.T) {
	app := newTestApp(t, nil)
	admin := app.setUp(t)
	ana := app.join(t, admin, "ana@kipitfit.test", "Ana")
	bo := app.join(t, admin, "bo@kipitfit.test", "Bo")
	var anaMe, boMe user
	ana.do("GET", "/api/me", nil, &anaMe)
	bo.do("GET", "/api/me", nil, &boMe)

	var sled exercise
	want(t, "Ana's custom exercise", ana.do("POST", "/api/exercises", map[string]any{"name": "Sled Push", "kind": "weight_reps", "primaryMuscles": []string{"quadriceps"}}, &sled),
		http.StatusCreated)
	squat := libraryExercise(t, ana, "Barbell Squat")
	id := ids.New()
	want(t, "Ana's workout", ana.do("PUT", "/api/workouts/"+id, map[string]any{
		"title": "Legs", "startedAt": time.Date(2026, 11, 20, 18, 0, 0, 0, time.UTC), "endedAt": time.Date(2026, 11, 20, 19, 0, 0, 0, time.UTC),
		"exercises": []map[string]any{
			{"exerciseId": squat.ID, "sets": []map[string]any{{"type": "warmup", "weightG": 60000, "reps": 5}, set(100000, 5)}},
			{"exerciseId": sled.ID, "sets": []map[string]any{set(80000, 20)}},
		},
	}, nil), http.StatusOK)

	want(t, "before they're friends", bo.do("POST", "/api/workouts/"+id+"/routine", map[string]any{}, nil), http.StatusNotFound)
	want(t, "Bo asks", bo.do("PUT", "/api/social/friends/"+anaMe.ID, nil, nil), http.StatusOK)
	want(t, "Ana accepts", ana.do("PUT", "/api/social/friends/"+boMe.ID, nil, nil), http.StatusOK)

	type routine struct {
		ID, Name  string
		Exercises []struct {
			ExerciseID string
			Exercise   exercise
			Sets       []struct {
				Type             string
				WeightG, RepsMin int
			}
		}
	}
	var r, again routine
	want(t, "save as routine", bo.do("POST", "/api/workouts/"+id+"/routine", map[string]any{}, &r), http.StatusCreated)
	if r.Name != "Legs" || len(r.Exercises) != 2 || r.Exercises[0].ExerciseID != squat.ID || r.Exercises[0].Sets[0].Type != "warmup" ||
		r.Exercises[0].Sets[1].WeightG != 100000 || r.Exercises[0].Sets[1].RepsMin != 5 {
		t.Fatalf("routine = %+v", r)
	}
	copied := r.Exercises[1].Exercise
	if copied.ID == sled.ID || copied.Name != "Sled Push" || !copied.Custom {
		t.Fatalf("Ana's exercise came over as %+v", copied)
	}
	want(t, "save again", bo.do("POST", "/api/workouts/"+id+"/routine", map[string]string{"name": "Legs B"}, &again), http.StatusCreated)
	if again.Name != "Legs B" || again.Exercises[1].ExerciseID != copied.ID {
		t.Errorf("second copy = %+v", again)
	}

	want(t, "Ana deletes hers", ana.do("DELETE", "/api/exercises/"+sled.ID, nil, nil), http.StatusNoContent)
	var mine exercise
	want(t, "Bo's copy stays", bo.do("GET", "/api/exercises/"+copied.ID, nil, &mine), http.StatusOK)
	if mine.Archived {
		t.Error("Bo's copy was archived with Ana's")
	}
	finish(t, bo, ids.New(), r.ID, copied.ID, time.Date(2026, 11, 22, 18, 0, 0, 0, time.UTC), set(80000, 20))
	want(t, "Ana can't touch Bo's routine", ana.do("DELETE", "/api/routines/"+r.ID, nil, nil), http.StatusNotFound)
}
