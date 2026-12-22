package main

import (
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"testing"
)

// Ana's agent plans a routine and changes it: only what it gives changes, and Bo's reaches none of it.
func TestJourneyAgentRoutines(t *testing.T) {
	app, ana, bo, agent := agentWorld(t)
	c, bos := app.agent(t, connectAgent(t, ana, agent, "read", "write").Access), app.agent(t, connectAgent(t, bo, agent, "read", "write").Access)
	var folder struct{ ID string }
	want(t, "folder", ana.do("POST", "/api/folders", map[string]string{"name": "Legs"}, &folder), http.StatusCreated)
	squat, plank := libraryExercise(t, ana, "Barbell Squat"), libraryExercise(t, ana, "Plank")

	var r toolRoutine
	c.call("create_routine", map[string]any{"name": "Leg day", "notes": "Slow", "folderId": folder.ID, "exercises": []map[string]any{
		{"exerciseId": squat.ID, "superset": "A", "restS": 180, "notes": "belt", "sets": []map[string]any{
			{"type": "warmup", "weightKg": 40, "repsMin": 10, "repsMax": 10}, {"weightKg": 61.235, "repsMin": 6, "repsMax": 8}}},
		{"exerciseId": plank.ID, "superset": "A", "sets": []map[string]any{{"durationS": 60}}},
	}}, &r)
	// In the app, in grams.
	var app1 struct {
		Routines []struct {
			ID, Name, Notes, FolderID string
			Exercises                 []struct {
				Superset, Notes string
				RestS           *int
				Sets            []struct {
					Type    string
					WeightG *int
				}
			}
		}
	}
	ana.do("GET", "/api/routines", nil, &app1)
	if len(app1.Routines) != 1 || app1.Routines[0].FolderID != folder.ID || len(app1.Routines[0].Exercises) != 2 {
		t.Fatalf("in the app %+v", app1)
	}
	if e := app1.Routines[0].Exercises[0]; e.Superset != "A" || *e.RestS != 180 || e.Notes != "belt" || *e.Sets[1].WeightG != 61235 || e.Sets[1].Type != "normal" {
		t.Fatalf("squats in the app %+v", e)
	}
	var list struct {
		Folders  []struct{ ID, Name string }
		Routines []struct {
			ID, Name, FolderID string
			Exercises          []string
		}
	}
	c.call("list_routines", nil, &list)
	if fmt.Sprint(list) != fmt.Sprintf("{[{%s Legs}] [{%s Leg day %s [Barbell Squat Plank]}]}", folder.ID, r.ID, folder.ID) {
		t.Fatalf("routines %+v", list)
	}

	// A new name leaves the rest as it was.
	var changed struct{ Was, Now toolRoutine }
	c.call("update_routine", map[string]any{"id": r.ID, "name": "Legs"}, &changed)
	same := r
	same.Name = "Legs"
	if !reflect.DeepEqual(changed.Was, r) || !reflect.DeepEqual(changed.Now, same) {
		t.Fatalf("renamed: was %+v, now %+v", changed.Was, changed.Now)
	}
	// What get_routine answers goes back as it is, a set heavier.
	var read map[string]any
	c.call("get_routine", map[string]any{"id": r.ID}, &read)
	exs := read["exercises"].([]any)
	exs[0].(map[string]any)["sets"].([]any)[1].(map[string]any)["weightKg"] = 65
	c.call("update_routine", map[string]any{"id": r.ID, "notes": "", "folderId": "", "exercises": exs}, &changed)
	if e := changed.Now.Exercises; changed.Now.Notes != "" || changed.Now.FolderID != "" || changed.Now.Name != "Legs" || len(e) != 2 || !slices.Equal(kgs(e[0].Sets), []float64{40, 65}) ||
		*e[0].RestS != 180 || e[0].Notes != "belt" || *e[1].Sets[0].DurationS != 60 {
		t.Fatalf("heavier %+v", changed.Now)
	}

	c.refused("create_routine", map[string]any{"name": "X", "exercises": []map[string]any{{"exerciseId": "nope", "sets": []any{}}}}, "no such exercise")
	c.refused("create_routine", map[string]any{"name": " ", "exercises": []any{}}, "1 to 100 characters")
	for _, heavy := range []float64{-1, 1000.001, 1e300} {
		c.refused("create_routine", map[string]any{"name": "X", "exercises": []map[string]any{{"exerciseId": squat.ID, "sets": []map[string]any{{"weightKg": heavy}}}}}, "out of range")
	}
	bos.refused("get_routine", map[string]any{"id": r.ID}, "no such routine")
	bos.refused("update_routine", map[string]any{"id": r.ID, "name": "Mine"}, "no such routine")
	bos.refused("create_routine", map[string]any{"name": "X", "folderId": folder.ID, "exercises": []any{}}, "folder")
	ana.do("GET", "/api/routines", nil, &app1)
	if len(app1.Routines) != 1 || app1.Routines[0].Name != "Legs" {
		t.Errorf("after what was refused %+v", app1)
	}
}

// Ana's agent adds her measurements, read back in the units it gave them in.
func TestJourneyAgentMeasurements(t *testing.T) {
	app, ana, bo, agent := agentWorld(t)
	want(t, "in pounds", ana.do("PATCH", "/api/me", map[string]string{"unit": "lb"}, nil), http.StatusOK)
	c := app.agent(t, connectAgent(t, ana, agent, "read", "write").Access)
	type measurement struct {
		Kind, Unit, MeasuredAt string
		Value                  float64
	}
	var m measurement
	for _, in := range []measurement{{"weight", "kg", "2026-11-02", 82.4}, {"body_fat", "%", "2026-11-03", 18.5}, {"arm_l", "cm", "2026-11-04", 36.2}} {
		c.call("add_measurement", map[string]any{"kind": in.Kind, "value": in.Value, "date": in.MeasuredAt}, &m)
		if in.MeasuredAt += "T12:00:00Z"; m != in {
			t.Errorf("added %+v, want %+v", m, in)
		}
	}
	var stored []struct {
		Kind  string
		Value int
	}
	ana.do("GET", "/api/measurements", nil, &stored)
	if fmt.Sprint(stored) != "[{weight 82400} {body_fat 185} {arm_l 362}]" {
		t.Errorf("in the app %v", stored)
	}
	var list struct {
		Unit         string
		Measurements []measurement
	}
	c.call("list_measurements", nil, &list)
	if len(list.Measurements) != 3 || list.Measurements[0].Kind != "arm_l" || list.Unit != "lb" {
		t.Errorf("measurements %+v", list)
	}
	c.call("list_measurements", map[string]any{"kind": "weight"}, &list)
	if len(list.Measurements) != 1 || list.Measurements[0].Value != 82.4 {
		t.Errorf("weights %+v", list)
	}
	c.refused("list_measurements", map[string]any{"kind": "mood"}, "unknown measurement kind")
	for part, in := range map[string]map[string]any{
		"unknown measurement kind": {"kind": "mood", "value": 1, "date": "2026-11-02"},
		"out of range":             {"kind": "body_fat", "value": 100.1, "date": "2026-11-02"},
		"in the future":            {"kind": "weight", "value": 80, "date": "2999-01-01"},
		"invalid date":             {"kind": "weight", "value": 80, "date": "today"},
	} {
		c.refused("add_measurement", in, part)
	}
	bos := app.agent(t, connectAgent(t, bo, agent, "read").Access)
	bos.call("list_measurements", nil, &list)
	if len(list.Measurements) != 0 {
		t.Errorf("Bo's agent reads %+v", list)
	}
}
