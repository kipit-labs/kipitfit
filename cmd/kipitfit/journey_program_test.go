package main

import (
	"net/http"
	"testing"
	"time"

	"github.com/kipit-labs/kipitfit/internal/ids"
)

type program struct {
	ID, Name string
	Weeks    int
	Days     []struct {
		Day       int
		RoutineID string
	}
	StartedAt *time.Time
	Last      *struct{ Week, Day int }
}

// A program of two routines over two weeks: build it, follow it, stop it. Each finished workout says which day it was;
// the workouts outlive the program, and nobody else reaches it.
func TestJourneyProgram(t *testing.T) {
	app := newTestApp(t, nil)
	me := app.setUp(t)
	other := app.join(t, me, "other@kipitfit.test", "Other")
	squat := libraryExercise(t, me, "Barbell Squat")
	routine := func(name string) string {
		var r struct{ ID string }
		want(t, "routine", me.do("POST", "/api/routines", map[string]any{"name": name, "exercises": []map[string]any{{"exerciseId": squat.ID}}}, &r), http.StatusCreated)
		return r.ID
	}
	heavy, light := routine("Heavy"), routine("Light")

	var p program
	body := map[string]any{"name": "Squat twice", "weeks": 2, "routines": []string{heavy, light}}
	want(t, "create", me.do("POST", "/api/programs", body, &p), http.StatusCreated)
	if len(p.Days) != 2 || p.Days[1].RoutineID != light || p.StartedAt != nil {
		t.Fatalf("program = %+v", p)
	}
	want(t, "no routine", me.do("POST", "/api/programs", map[string]any{"name": "Empty", "weeks": 2}, nil), http.StatusBadRequest)
	want(t, "someone else's routine", other.do("POST", "/api/programs", body, nil), http.StatusNotFound)
	want(t, "start", me.do("PUT", "/api/programs/"+p.ID+"/active", nil, nil), http.StatusNoContent)

	list := func(c *client) []program {
		var ps []program
		want(t, "list", c.do("GET", "/api/programs", nil, &ps), http.StatusOK)
		return ps
	}
	day := time.Now().UTC().AddDate(0, 0, -7).Truncate(time.Second)
	train := func(id, routineID string, week, n int) {
		want(t, "finish", me.do("PUT", "/api/workouts/"+id, map[string]any{"title": "Squat", "routineId": routineID, "startedAt": day, "endedAt": day.Add(time.Hour),
			"program":   map[string]any{"id": p.ID, "week": week, "day": n},
			"exercises": []map[string]any{{"exerciseId": squat.ID, "sets": []map[string]any{set(100000, 5)}}}}, nil), http.StatusOK)
	}
	first, second := ids.New(), ids.New()
	train(first, heavy, 0, 0)
	train(second, light, 0, 1)
	train(second, light, 0, 1) // a retry
	if got := list(me)[0]; got.StartedAt == nil || got.Last == nil || got.Last.Week != 0 || got.Last.Day != 1 {
		t.Errorf("after two workouts = %+v", got)
	}
	// A day no program has doesn't keep the workout from being saved.
	train(ids.New(), heavy, -1, 99)

	if len(list(other)) != 0 {
		t.Error("other sees the program")
	}
	for _, r := range [][2]string{{"PUT", ""}, {"DELETE", ""}, {"PUT", "/active"}, {"DELETE", "/active"}} {
		var in any
		if r == [2]string{"PUT", ""} {
			var theirs struct{ ID string }
			other.do("POST", "/api/routines", map[string]any{"name": "Theirs"}, &theirs)
			in = map[string]any{"name": "Mine now", "weeks": 1, "routines": []string{theirs.ID}}
		}
		want(t, "other's "+r[0]+r[1], other.do(r[0], "/api/programs/"+p.ID+r[1], in, nil), http.StatusNotFound)
	}

	body["weeks"] = 6
	want(t, "longer", me.do("PUT", "/api/programs/"+p.ID, body, &p), http.StatusOK)
	if p.Weeks != 6 || p.Last == nil {
		t.Errorf("made longer = %+v", p)
	}
	want(t, "stop", me.do("DELETE", "/api/programs/"+p.ID+"/active", nil, nil), http.StatusNoContent)
	if list(me)[0].StartedAt != nil {
		t.Error("still followed once stopped")
	}
	want(t, "delete", me.do("DELETE", "/api/programs/"+p.ID, nil, nil), http.StatusNoContent)
	var page struct{ Workouts []workout }
	me.do("GET", "/api/workouts", nil, &page)
	if len(page.Workouts) != 3 {
		t.Errorf("workouts once the program is gone = %d", len(page.Workouts))
	}
}
