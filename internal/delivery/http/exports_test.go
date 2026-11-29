package http

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// The exports download your own data only, the CSV in the asked zone.
func TestExportAPI(t *testing.T) {
	a := newAPI(t)
	admin, friend := twoSessions(t, a)
	if w := upload(a, "/api/import", admin, strongCSV, map[string]string{"unit": "lb", "tz": "America/New_York"}); w.Code != http.StatusOK {
		t.Fatalf("import: %d %s", w.Code, w.Body)
	}
	w := do(a, "GET", "/api/export.csv?tz=America/New_York", "", admin, "")
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "text/csv; charset=utf-8" ||
		!strings.HasPrefix(w.Header().Get("Content-Disposition"), `attachment; filename="kipitfit-`) ||
		!strings.Contains(w.Body.String(), `Legs,"21 Nov 2026, 18:00","21 Nov 2026, 19:05",,Squat (Barbell),,,0,normal,102.058,5,,,`) {
		t.Errorf("csv: %d %v\n%s", w.Code, w.Header(), w.Body)
	}
	if w := do(a, "GET", "/api/export.csv?tz=Mars/Base", "", admin, ""); w.Code != http.StatusBadRequest {
		t.Errorf("bad zone: %d", w.Code)
	}
	if w := do(a, "GET", "/api/export.csv", "", friend, ""); strings.Count(w.Body.String(), "\n") != 1 {
		t.Errorf("friend's csv has rows: %s", w.Body)
	}
	w = do(a, "GET", "/api/export.json", "", admin, "")
	var d struct {
		Account   struct{ Email string }
		Exercises []struct{ Name string }
		Workouts  []struct{ Title string }
	}
	if err := json.Unmarshal(w.Body.Bytes(), &d); err != nil || w.Code != http.StatusOK || d.Account.Email != "admin@b.c" ||
		len(d.Workouts) != 1 || len(d.Exercises) != 2 || strings.Contains(w.Body.String(), "password") {
		t.Errorf("json: %d %v %s", w.Code, err, w.Body)
	}
}
