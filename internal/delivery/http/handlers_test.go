package http

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// The routes no other test reaches, each with its plain answer.
func TestMoreRoutes(t *testing.T) {
	a := newAPI(t)
	me, _ := twoSessions(t, a)
	var ex struct{ ID string }
	w := do(a, "POST", "/api/exercises", `{"name":"Landmine Press","kind":"weight_reps","primaryMuscles":["shoulders"]}`, me, "")
	_ = json.Unmarshal(w.Body.Bytes(), &ex)
	rest := `{"endsAt":"` + time.Now().Add(time.Minute).UTC().Format(time.RFC3339) + `","endpoint":"https://web.push.apple.com/none"}`
	for _, tt := range []struct {
		method, path, body string
		want               int
	}{
		{"PATCH", "/api/exercises/" + ex.ID, `{"name":"Landmine Press 2","kind":"weight_reps","primaryMuscles":["shoulders"]}`, http.StatusOK},
		{"PATCH", "/api/exercises/" + ex.ID, `{"name":1}`, http.StatusBadRequest},
		{"GET", "/api/folders", "", http.StatusOK},
		{"PUT", "/api/push/rest", rest, http.StatusBadRequest}, // no such subscription
		{"PUT", "/api/push/rest", `{"endsAt":1}`, http.StatusBadRequest},
		{"DELETE", "/api/push/rest", "", http.StatusNoContent},
		{"GET", "/api/workouts/nope/card.png", "", http.StatusNotFound},
	} {
		if w := do(a, tt.method, tt.path, tt.body, me, ""); w.Code != tt.want {
			t.Errorf("%s %s: %d %s, want %d", tt.method, tt.path, w.Code, w.Body, tt.want)
		}
	}
}

// The workout page serves the app's index as it is for a workout no one may see.
func TestWorkoutPageUnknown(t *testing.T) {
	a := newAPI(t)
	h := SecureHeaders(a.WorkoutPage([]byte("<html><title>kipitfit</title></html>")), true)
	r := httptest.NewRequest("GET", "/workouts/nope", nil)
	r.SetPathValue("id", "nope")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if !strings.Contains(w.Body.String(), "<title>kipitfit</title>") || w.Header().Get("Strict-Transport-Security") == "" {
		t.Errorf("page: %s %v", w.Body, w.Header())
	}
}
