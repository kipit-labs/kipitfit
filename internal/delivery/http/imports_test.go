package http

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const strongCSV = "Date,Workout Name,Duration,Exercise Name,Set Order,Weight,Reps,Distance,Seconds,Notes,Workout Notes,RPE\n" +
	"2026-11-21 18:00:00,Legs,1h 5m,Squat (Barbell),1,225,5,0,0,,,\n" +
	"2026-11-21 18:00:00,Legs,1h 5m,Zercher Walk,1,0,0,40,30,,,\n"

// upload posts a multipart form; file "" leaves the file out.
func upload(a *API, path, cookie, file string, fields map[string]string) *httptest.ResponseRecorder {
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	for k, v := range fields {
		_ = mw.WriteField(k, v)
	}
	if file != "" {
		fw, _ := mw.CreateFormFile("file", "export.csv")
		_, _ = fw.Write([]byte(file))
	}
	_ = mw.Close()
	r := httptest.NewRequest("POST", path, &body)
	r.Header.Set("Content-Type", mw.FormDataContentType())
	r.AddCookie(&http.Cookie{Name: sessionCookie, Value: cookie})
	w := httptest.NewRecorder()
	a.ServeHTTP(w, r)
	return w
}

// A preview then an import, in the phone's zone and the unit picked; the
// handler tests have no library, so both exercises are new.
func TestImportAPI(t *testing.T) {
	a := newAPI(t)
	admin, _ := twoSessions(t, a)
	form := map[string]string{"unit": "lb", "tz": "America/New_York"}
	w := upload(a, "/api/import/preview", admin, strongCSV, form)
	var p struct {
		Source    string
		Workouts  int
		New       int
		Exercises []struct {
			Name     string
			Kind     string
			Exercise *struct{ ID, Name string }
		}
	}
	if _ = json.Unmarshal(w.Body.Bytes(), &p); w.Code != http.StatusOK || p.Source != "strong" || p.Workouts != 1 || p.New != 1 || len(p.Exercises) != 2 {
		t.Fatalf("preview: %d %s", w.Code, w.Body)
	}
	if p.Exercises[1].Exercise != nil || p.Exercises[1].Kind != "distance_duration" {
		t.Errorf("walk: %+v", p.Exercises[1])
	}
	w = upload(a, "/api/import", admin, strongCSV, map[string]string{"unit": "lb", "tz": "America/New_York", "mapping": `{"Zercher Walk":""}`})
	if w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != `{"imported":1,"skipped":0,"exercises":2}` {
		t.Fatalf("import: %d %s", w.Code, w.Body)
	}
	w = do(a, "GET", "/api/workouts", "", admin, "")
	if !strings.Contains(w.Body.String(), `"startedAt":"2026-11-21T23:00:00Z"`) || !strings.Contains(w.Body.String(), `"weightG":102058`) ||
		!strings.Contains(w.Body.String(), `"visibility":"private"`) {
		t.Errorf("history: %s", w.Body)
	}
	if w := upload(a, "/api/import", admin, strongCSV, form); !strings.Contains(w.Body.String(), `"skipped":1`) {
		t.Errorf("again: %d %s", w.Code, w.Body)
	}
}

func TestImportAPIErrors(t *testing.T) {
	a := newAPI(t)
	admin, _ := twoSessions(t, a)
	for name, c := range map[string]struct {
		file   string
		fields map[string]string
		status int
		code   string
	}{
		"no file":     {"", nil, http.StatusBadRequest, "invalid_body"},
		"not csv":     {"hello", nil, http.StatusBadRequest, "import_format"},
		"no workouts": {"Date,Workout Name,Exercise Name,Set Order\n", nil, http.StatusBadRequest, "import_empty"},
		"bad zone":    {strongCSV, map[string]string{"tz": "Mars/Base"}, http.StatusBadRequest, "invalid_body"},
		"bad mapping": {strongCSV, map[string]string{"mapping": "{"}, http.StatusBadRequest, "invalid_body"},
		"too big":     {strings.Repeat("x", 11<<20), nil, http.StatusRequestEntityTooLarge, "file_too_large"},
	} {
		path := "/api/import/preview"
		if c.fields["mapping"] != "" {
			path = "/api/import"
		}
		if w := upload(a, path, admin, c.file, c.fields); w.Code != c.status || code(t, w) != c.code {
			t.Errorf("%s: %d %s", name, w.Code, w.Body)
		}
	}
	if w := do(a, "POST", "/api/import", `{}`, admin, ""); w.Code != http.StatusBadRequest || code(t, w) != "invalid_body" {
		t.Errorf("json body: %d %s", w.Code, w.Body)
	}
}
