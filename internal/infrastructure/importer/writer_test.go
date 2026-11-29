package importer

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

// What the writer writes, the parser reads back the same.
func TestWriteRoundTrip(t *testing.T) {
	start := time.Date(2026, 11, 21, 17, 0, 0, 0, time.UTC)
	rpe := domain.Tenths(85)
	in := []domain.ImportedWorkout{{
		Title: `Push "heavy", day`, Notes: "Line one\nline two", StartedAt: start, EndedAt: start.Add(65 * time.Minute),
		Exercises: []domain.ImportedExercise{
			{Name: "Bench Press", Superset: "B", Notes: "Elbows in", Sets: []domain.WorkoutSet{
				{Type: domain.SetWarmup, WeightG: ptr(40_000), Reps: ptr(10)},
				{Type: domain.SetNormal, WeightG: ptr(102_058), Reps: ptr(5), RPE: &rpe},
			}},
			{Name: "Row", Superset: "B", Sets: []domain.WorkoutSet{{Type: domain.SetDrop, WeightG: ptr(60_000), Reps: ptr(8)}}},
			{Name: "Run", Sets: []domain.WorkoutSet{{Type: domain.SetFailure, DistanceM: ptr(5_200), DurationS: ptr(1_800)}}},
		},
	}}
	var buf bytes.Buffer
	if err := (Writer{}).WriteWorkouts(&buf, in, paris); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(buf.String(), "title,start_time,end_time,description,exercise_title,superset_id,") ||
		!strings.Contains(buf.String(), `"21 Nov 2026, 18:00"`) {
		t.Fatalf("csv =\n%s", buf.String())
	}
	f, err := Parser{}.ParseWorkouts(buf.Bytes(), domain.UnitLb, paris)
	if err != nil || f.Source != domain.SourceHevy || len(f.Workouts) != 1 {
		t.Fatalf("read back = %+v, %v", f, err)
	}
	w := f.Workouts[0]
	if w.Title != in[0].Title || w.Notes != in[0].Notes || !w.StartedAt.Equal(start) || !w.EndedAt.Equal(in[0].EndedAt) || len(w.Exercises) != 3 {
		t.Fatalf("workout = %+v", w)
	}
	bench, row, run := w.Exercises[0], w.Exercises[1], w.Exercises[2]
	if bench.Superset != "A" || row.Superset != "A" || run.Superset != "" || bench.Notes != "Elbows in" {
		t.Errorf("supersets, notes = %+v %+v %+v", bench, row, run)
	}
	if s := bench.Sets[1]; *s.WeightG != 102_058 || *s.Reps != 5 || *s.RPE != 85 || bench.Sets[0].Type != domain.SetWarmup {
		t.Errorf("bench = %+v", bench.Sets)
	}
	if row.Sets[0].Type != domain.SetDrop || run.Sets[0].Type != domain.SetFailure || *run.Sets[0].DistanceM != 5_200 || *run.Sets[0].DurationS != 1_800 {
		t.Errorf("row, run = %+v %+v", row.Sets, run.Sets)
	}
}
