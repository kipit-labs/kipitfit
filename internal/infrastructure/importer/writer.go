package importer

import (
	"encoding/csv"
	"io"
	"strconv"
	"time"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

// Writer writes Hevy CSV exports.
type Writer struct{}

var _ domain.WorkoutFileWriter = Writer{}

var hevyHeader = []string{"title", "start_time", "end_time", "description", "exercise_title", "superset_id", "exercise_notes",
	"set_index", "set_type", "weight_kg", "reps", "distance_km", "duration_seconds", "rpe"}

var hevySetTypes = map[domain.SetType]string{
	domain.SetNormal: "normal", domain.SetWarmup: "warmup", domain.SetDrop: "dropset", domain.SetFailure: "failure",
}

func (Writer) WriteWorkouts(out io.Writer, workouts []domain.ImportedWorkout, loc *time.Location) error {
	cw := csv.NewWriter(out)
	if err := cw.Write(hevyHeader); err != nil {
		return err
	}
	const layout = "2 Jan 2006, 15:04"
	for _, w := range workouts {
		start, end := w.StartedAt.In(loc).Format(layout), w.EndedAt.In(loc).Format(layout)
		for _, e := range w.Exercises {
			superset := ""
			if e.Superset != "" {
				superset = strconv.Itoa(int(e.Superset[0] - 'A'))
			}
			for i, s := range e.Sets {
				var rpe string
				if s.RPE != nil {
					rpe = strconv.FormatFloat(float64(*s.RPE)/10, 'f', -1, 64)
				}
				if err := cw.Write([]string{w.Title, start, end, w.Notes, e.Name, superset, e.Notes, strconv.Itoa(i), hevySetTypes[s.Type],
					decimal(s.WeightG, 1000), decimal(s.Reps, 1), decimal(s.DistanceM, 1000), decimal(s.DurationS, 1), rpe}); err != nil {
					return err
				}
			}
		}
	}
	cw.Flush()
	return cw.Error()
}

// decimal is v divided by per, "" for no value.
func decimal(v *int, per float64) string {
	if v == nil {
		return ""
	}
	return strconv.FormatFloat(float64(*v)/per, 'f', -1, 64)
}
