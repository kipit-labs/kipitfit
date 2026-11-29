package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"
)

// upload posts a Strong or Hevy export with its form fields, decoding a 2xx answer into out.
func (c *client) upload(path, file string, fields map[string]string, out any) response {
	c.t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	for k, v := range fields {
		_ = mw.WriteField(k, v)
	}
	fw, _ := mw.CreateFormFile("file", "export.csv")
	_, _ = fw.Write([]byte(file))
	_ = mw.Close()
	req, _ := http.NewRequestWithContext(context.Background(), "POST", c.base+path, &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	res, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	if out != nil && res.StatusCode < 300 {
		if err := json.Unmarshal(raw, out); err != nil {
			c.t.Fatalf("%s: decode %v: %s", path, err, raw)
		}
	}
	return response{status: res.StatusCode, body: raw, header: res.Header}
}

// A member brings a Strong history in pounds, matched to the library, sees
// it in their history, a second import adds nothing, and their export
// reads back the same.
func TestJourneyImport(t *testing.T) {
	app := newTestApp(t, nil)
	admin := app.setUp(t)
	ana := app.join(t, admin, "ana@kipitfit.test", "Ana")
	strong := "Date;Workout Name;Duration;Exercise Name;Set Order;Weight;Reps;Distance;Seconds;Notes;Workout Notes;RPE\n" +
		"2026-11-21 18:00:00;Legs;1h 5m;Squat (Barbell);W;135;5;;;;Felt strong;\n" +
		"2026-11-21 18:00:00;Legs;1h 5m;Squat (Barbell);1;225;5;;;;Felt strong;8,5\n" +
		"2026-11-21 18:00:00;Legs;1h 5m;Zercher Carry;1;;;1;30;;Felt strong;\n" +
		"2026-11-21 18:00:00;Legs;1h 5m;Squat (Barbell);Rest Timer;;;;90;;;\n"
	form := map[string]string{"unit": "lb", "tz": "Europe/Paris"}
	var p struct {
		Source    string
		New       int
		Exercises []struct {
			Name     string
			Exercise *struct{ ID, Name string }
		}
	}
	want(t, "preview", ana.upload("/api/import/preview", strong, form, &p), http.StatusOK)
	if p.Source != "strong" || p.New != 1 || len(p.Exercises) != 2 || p.Exercises[0].Exercise == nil ||
		p.Exercises[0].Exercise.Name != "Barbell Squat" || p.Exercises[1].Exercise != nil {
		t.Fatalf("preview = %+v", p)
	}
	var res struct{ Imported, Skipped, Exercises int }
	want(t, "import", ana.upload("/api/import", strong, form, &res), http.StatusOK)
	if res.Imported != 1 || res.Exercises != 1 {
		t.Fatalf("import = %+v", res)
	}

	var page struct {
		Workouts []struct {
			ID, Title, Notes, Visibility string
			StartedAt, EndedAt           string
			Exercises                    []struct {
				Exercise struct{ Name, Kind string }
				Sets     []struct {
					Type      string
					WeightG   *int
					RPE       *float64
					DistanceM *int
				}
			}
		}
	}
	ana.do("GET", "/api/workouts", nil, &page)
	if len(page.Workouts) != 1 {
		t.Fatalf("history = %+v", page)
	}
	w := page.Workouts[0]
	// Paris is UTC+1 in November; 225 lb is 102 058 g.
	if w.Title != "Legs" || w.Notes != "Felt strong" || w.Visibility != "private" || w.StartedAt != "2026-11-21T17:00:00Z" ||
		w.EndedAt != "2026-11-21T18:05:00Z" || len(w.Exercises) != 2 {
		t.Fatalf("workout = %+v", w)
	}
	sq := w.Exercises[0]
	if sq.Exercise.Name != "Barbell Squat" || len(sq.Sets) != 2 || sq.Sets[0].Type != "warmup" || *sq.Sets[1].WeightG != 102_058 || *sq.Sets[1].RPE != 8.5 {
		t.Errorf("squat = %+v", sq)
	}
	if c := w.Exercises[1]; c.Exercise.Name != "Zercher Carry" || c.Exercise.Kind != "distance_duration" || *c.Sets[0].DistanceM != 1609 { // a mile: the bare column follows the unit
		t.Errorf("carry = %+v", c)
	}

	want(t, "again", ana.upload("/api/import", strong, form, &res), http.StatusOK)
	if res.Imported != 0 || res.Skipped != 1 || res.Exercises != 0 {
		t.Errorf("again = %+v", res)
	}
	r := ana.upload("/api/import/preview", strings.Repeat("x", 100), form, nil)
	want(t, "not an export", r, http.StatusBadRequest, "import_format")

	// Her export, a Hevy CSV, reads back as the same workout with the same exercises.
	r = ana.do("GET", "/api/export.csv?tz=Europe/Paris", nil, nil)
	want(t, "export", r, http.StatusOK)
	want(t, "preview the export", ana.upload("/api/import/preview", r.String(), map[string]string{"tz": "Europe/Paris"}, &p), http.StatusOK)
	if p.Source != "hevy" || p.New != 0 || len(p.Exercises) != 2 || p.Exercises[0].Exercise.Name != "Barbell Squat" ||
		p.Exercises[1].Exercise.Name != "Zercher Carry" {
		t.Errorf("export read back = %+v", p)
	}
	var all struct{ Workouts []struct{ Title string } }
	want(t, "json export", ana.do("GET", "/api/export.json", nil, &all), http.StatusOK)
	if len(all.Workouts) != 1 {
		t.Errorf("json export = %+v", all)
	}
}
