package main

import (
	"net/http"
	"testing"
	"time"
)

// A member logs weigh-ins and a waist, sees them in order, and removes one.
func TestJourneyMeasurements(t *testing.T) {
	app := newTestApp(t, nil)
	admin := app.setUp(t)
	ana := app.join(t, admin, "ana@kipitfit.test", "Ana")
	type measurement struct {
		ID         string
		Kind       string
		Value      int
		MeasuredAt time.Time
	}
	day := time.Date(2026, 11, 20, 7, 30, 0, 0, time.UTC)
	add := func(kind string, value int, at time.Time) measurement {
		var m measurement
		want(t, "add "+kind, ana.do("POST", "/api/measurements", map[string]any{"kind": kind, "value": value, "measuredAt": at}, &m), http.StatusCreated)
		return m
	}
	add("weight", 81_000, day.AddDate(0, 0, 7))
	first := add("weight", 82_000, day)
	add("waist", 830, day)
	want(t, "body fat over 100 %", ana.do("POST", "/api/measurements", map[string]any{"kind": "body_fat", "value": 1200, "measuredAt": day}, nil),
		http.StatusBadRequest, "measurement_value_invalid")

	var list []measurement
	ana.do("GET", "/api/measurements", nil, &list)
	if len(list) != 3 || list[0].ID != first.ID || list[2].Value != 81_000 || !list[0].MeasuredAt.Equal(day) {
		t.Fatalf("list = %+v", list)
	}
	bo := app.join(t, admin, "bo@kipitfit.test", "Bo")
	want(t, "Bo deletes Ana's", bo.do("DELETE", "/api/measurements/"+first.ID, nil, nil), http.StatusNotFound)
	want(t, "Ana deletes hers", ana.do("DELETE", "/api/measurements/"+first.ID, nil, nil), http.StatusNoContent)
	ana.do("GET", "/api/measurements", nil, &list)
	if len(list) != 2 {
		t.Errorf("after delete = %+v", list)
	}
}
