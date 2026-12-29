package main

import (
	"net/http"
	"testing"
	"time"

	"github.com/kipit-labs/kipitfit/internal/ids"
)

// What the phone suggests the next weight from: the last workouts of the exercises in one's routines, the step one set
// for each, and whether one wants suggestions at all.
func TestJourneySuggestedWeights(t *testing.T) {
	app := newTestApp(t, nil)
	me := app.setUp(t)
	other := app.join(t, me, "other@kipitfit.test", "Other")
	squat, curl := libraryExercise(t, me, "Barbell Squat"), libraryExercise(t, me, "Dumbbell Bicep Curl")

	var routine struct{ ID string }
	want(t, "routine", me.do("POST", "/api/routines", map[string]any{"name": "Leg day", "exercises": []map[string]any{
		{"exerciseId": squat.ID, "sets": []map[string]any{{"type": "normal", "repsMin": 5, "repsMax": 5}}}}}, &routine), http.StatusCreated)

	type recent map[string]struct {
		StepG    *int
		Sessions []struct {
			RoutineID string
			Times     [][]struct{ WeightG, Reps int }
		}
	}
	var got recent
	want(t, "recent", me.do("GET", "/api/recent", nil, &got), http.StatusOK)
	if r, ok := got[squat.ID]; !ok || len(got) != 1 || len(r.Sessions) != 0 {
		t.Fatalf("recent before any workout = %+v", got)
	}

	day := time.Now().UTC().AddDate(0, 0, -7).Truncate(time.Second)
	finish(t, me, ids.New(), routine.ID, squat.ID, day, set(100000, 5))
	finish(t, me, ids.New(), routine.ID, squat.ID, day.AddDate(0, 0, 2), set(102500, 5))
	finish(t, me, ids.New(), "", curl.ID, day.AddDate(0, 0, 3), set(12000, 12)) // in no routine
	want(t, "step", me.do("PUT", "/api/exercises/"+squat.ID+"/step", map[string]any{"stepG": 5000}, nil), http.StatusNoContent)
	got = nil
	me.do("GET", "/api/recent", nil, &got)
	r := got[squat.ID]
	if len(got) != 1 || r.StepG == nil || *r.StepG != 5000 || len(r.Sessions) != 2 || r.Sessions[0].RoutineID != routine.ID || r.Sessions[0].Times[0][0].WeightG != 102500 {
		t.Errorf("recent = %+v", got)
	}
	want(t, "step out of bounds", me.do("PUT", "/api/exercises/"+squat.ID+"/step", map[string]any{"stepG": 0}, nil), http.StatusBadRequest)
	want(t, "step of no exercise", me.do("PUT", "/api/exercises/nope/step", map[string]any{"stepG": 5000}, nil), http.StatusNotFound)
	want(t, "step forgotten", me.do("PUT", "/api/exercises/"+squat.ID+"/step", map[string]any{"stepG": nil}, nil), http.StatusNoContent)
	got = nil
	me.do("GET", "/api/recent", nil, &got)
	if got[squat.ID].StepG != nil {
		t.Errorf("step once forgotten = %v", *got[squat.ID].StepG)
	}

	// On until turned off, and kept with the account.
	var account struct{ SuggestOff bool }
	me.do("GET", "/api/me", nil, &account)
	if account.SuggestOff {
		t.Error("suggestions start off")
	}
	want(t, "off", me.do("PATCH", "/api/me", map[string]any{"suggestOff": true}, nil), http.StatusOK)
	want(t, "another setting", me.do("PATCH", "/api/me", map[string]any{"unit": "lb"}, nil), http.StatusOK)
	me.do("GET", "/api/me", nil, &account)
	if !account.SuggestOff {
		t.Error("suggestions back on")
	}

	got = nil
	other.do("GET", "/api/recent", nil, &got)
	if len(got) != 0 {
		t.Errorf("other's recent = %+v", got)
	}
}
