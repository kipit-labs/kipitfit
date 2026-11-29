package http

import (
	"encoding/json"
	"net/http"
	"testing"
)

// Measurements are yours alone: added, listed oldest first, deleted by you only.
func TestMeasurementsAPI(t *testing.T) {
	a := newAPI(t)
	admin, friend := twoSessions(t, a)

	if w := do(a, "GET", "/api/measurements", "", admin, ""); w.Code != http.StatusOK || w.Body.String() != "[]\n" {
		t.Errorf("none yet: %d %s", w.Code, w.Body)
	}
	w := do(a, "POST", "/api/measurements", `{"kind":"weight","value":80500,"measuredAt":"2026-11-20T08:00:00Z"}`, admin, "")
	var m struct {
		ID         string
		Kind       string
		Value      int
		MeasuredAt string
	}
	if _ = json.Unmarshal(w.Body.Bytes(), &m); w.Code != http.StatusCreated || m.ID == "" || m.Kind != "weight" || m.Value != 80500 || m.MeasuredAt != "2026-11-20T08:00:00Z" {
		t.Fatalf("add: %d %s", w.Code, w.Body)
	}
	for body, want := range map[string]string{
		`{"kind":"height","value":1800,"measuredAt":"2026-11-20T08:00:00Z"}`:  "measurement_kind_invalid",
		`{"kind":"weight","value":-1,"measuredAt":"2026-11-20T08:00:00Z"}`:    "measurement_value_invalid",
		`{"kind":"weight","value":80000,"measuredAt":"2999-01-01T00:00:00Z"}`: "measurement_date_invalid",
		`{"kind":"weight","value":80000}`:                                     "measurement_date_invalid",
		`{"kind":"weight","value":80.5,"measuredAt":"2026-11-20T08:00:00Z"}`:  "invalid_body",
	} {
		if w := do(a, "POST", "/api/measurements", body, admin, ""); w.Code != http.StatusBadRequest || code(t, w) != want {
			t.Errorf("%s: %d %s", body, w.Code, w.Body)
		}
	}
	if w := do(a, "GET", "/api/measurements", "", friend, ""); w.Body.String() != "[]\n" {
		t.Errorf("someone else's list: %s", w.Body)
	}
	if w := do(a, "DELETE", "/api/measurements/"+m.ID, "", friend, ""); w.Code != http.StatusNotFound {
		t.Errorf("someone else deletes: %d %s", w.Code, w.Body)
	}
	if w := do(a, "DELETE", "/api/measurements/"+m.ID, "", admin, ""); w.Code != http.StatusNoContent {
		t.Errorf("delete: %d %s", w.Code, w.Body)
	}
	if w := do(a, "DELETE", "/api/measurements/"+m.ID, "", admin, ""); w.Code != http.StatusNotFound {
		t.Errorf("delete twice: %d %s", w.Code, w.Body)
	}
}
