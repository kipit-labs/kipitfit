// Package importer reads the workout history other apps export: Hevy's and
// Strong's CSV files.
package importer

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

const gramsPerLb = 453.59237

// Parser reads Hevy and Strong exports.
type Parser struct{}

var _ domain.WorkoutFileParser = Parser{}

// row reads a CSV line by column name; a missing column reads "".
type row struct {
	cols   map[string]int
	fields []string
}

func (r row) get(name string) string {
	if i, ok := r.cols[name]; ok && i < len(r.fields) {
		return strings.TrimSpace(r.fields[i])
	}
	return ""
}

func (r row) has(name string) bool { _, ok := r.cols[name]; return ok }

func (Parser) ParseWorkouts(data []byte, unit domain.Unit, loc *time.Location) (domain.WorkoutFile, error) {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	if !utf8.Valid(data) {
		return domain.WorkoutFile{}, domain.ErrImportFormat
	}
	header, _, _ := bytes.Cut(data, []byte("\n"))
	cr := csv.NewReader(bytes.NewReader(data))
	if bytes.Count(header, []byte(";")) > bytes.Count(header, []byte(",")) {
		cr.Comma = ';'
	}
	cr.FieldsPerRecord = -1
	lines, err := cr.ReadAll()
	if err != nil || len(lines) == 0 {
		return domain.WorkoutFile{}, domain.ErrImportFormat
	}
	cols := map[string]int{}
	for i, h := range lines[0] {
		cols[strings.ToLower(strings.TrimSpace(h))] = i
	}
	var f domain.WorkoutFile
	var read func(row) (key string, w domain.ImportedWorkout, ex string, set domain.WorkoutSet, ok bool, err error)
	switch first := (row{cols: cols}); {
	case first.has("exercise_title") && first.has("start_time"):
		f.Source, read = domain.SourceHevy, func(r row) (string, domain.ImportedWorkout, string, domain.WorkoutSet, bool, error) {
			return hevyRow(r, loc)
		}
	case first.has("exercise name") && first.has("date") && first.has("set order"):
		f.Source, read = domain.SourceStrong, func(r row) (string, domain.ImportedWorkout, string, domain.WorkoutSet, bool, error) {
			return strongRow(r, unit, loc)
		}
	default:
		return domain.WorkoutFile{}, domain.ErrImportFormat
	}
	at := map[string]int{}                      // workout key → index in f.Workouts
	supersets := map[string]map[string]string{} // workout key → Hevy superset id → letter
	for n, fields := range lines[1:] {
		r := row{cols: cols, fields: fields}
		key, w, name, set, ok, err := read(r)
		if err != nil {
			return domain.WorkoutFile{}, fmt.Errorf("%w: line %d: %w", domain.ErrImportFormat, n+2, err)
		}
		if !ok {
			continue
		}
		i, seen := at[key]
		if !seen {
			i = len(f.Workouts)
			at[key] = i
			f.Workouts = append(f.Workouts, w)
		}
		wk := &f.Workouts[i]
		// Consecutive rows of one exercise are its sets; the same exercise
		// further down is another round of it.
		if k := len(wk.Exercises); k == 0 || wk.Exercises[k-1].Name != name {
			e := domain.ImportedExercise{Name: name, Notes: r.get("exercise_notes")}
			if id := r.get("superset_id"); id != "" {
				if supersets[key] == nil {
					supersets[key] = map[string]string{}
				}
				l, ok := supersets[key][id]
				if n := len(supersets[key]); !ok && n < 26 {
					l = string(rune('A' + n))
					supersets[key][id] = l
				}
				e.Superset = l
			}
			wk.Exercises = append(wk.Exercises, e)
		}
		e := &wk.Exercises[len(wk.Exercises)-1]
		if note := r.get("notes"); note != "" && e.Notes == "" {
			e.Notes = note // Strong writes the note on a set
		}
		e.Sets = append(e.Sets, set)
	}
	// Exports run newest first or oldest first; the oldest goes first here.
	slices.SortStableFunc(f.Workouts, func(a, b domain.ImportedWorkout) int { return a.StartedAt.Compare(b.StartedAt) })
	return f, nil
}

func hevyRow(r row, loc *time.Location) (string, domain.ImportedWorkout, string, domain.WorkoutSet, bool, error) {
	const layout = "2 Jan 2006, 15:04"
	start, err := time.ParseInLocation(layout, r.get("start_time"), loc)
	if err != nil {
		return "", domain.ImportedWorkout{}, "", domain.WorkoutSet{}, false, err
	}
	end, err := time.ParseInLocation(layout, r.get("end_time"), loc)
	if err != nil {
		end = start
	}
	w := domain.ImportedWorkout{Title: r.get("title"), Notes: r.get("description"), StartedAt: start.UTC(), EndedAt: end.UTC()}
	set := domain.WorkoutSet{Type: domain.SetNormal}
	switch r.get("set_type") {
	case "warmup":
		set.Type = domain.SetWarmup
	case "dropset":
		set.Type = domain.SetDrop
	case "failure":
		set.Type = domain.SetFailure
	}
	if set.WeightG, err = weight(r, "weight_kg", "weight_lbs", ""); err == nil {
		set.Reps, err = integer(r.get("reps"))
	}
	if err == nil {
		set.DurationS, err = integer(r.get("duration_seconds"))
	}
	if err == nil {
		set.DistanceM, err = distance(r, "distance_km", "distance_miles", "", "")
	}
	set.RPE = rpe(r.get("rpe"))
	key := r.get("start_time") + "\x00" + r.get("title")
	return key, w, r.get("exercise_title"), set, err == nil, err
}

var strongDuration = regexp.MustCompile(`^(?:(\d+)h)?\s*(?:(\d+)m)?\s*(?:(\d+)s)?$`)

func strongRow(r row, unit domain.Unit, loc *time.Location) (string, domain.ImportedWorkout, string, domain.WorkoutSet, bool, error) {
	start, err := time.ParseInLocation("2006-01-02 15:04:05", r.get("date"), loc)
	if err != nil {
		return "", domain.ImportedWorkout{}, "", domain.WorkoutSet{}, false, err
	}
	var length time.Duration
	if s := r.get("duration (sec)"); s != "" {
		n, _ := strconv.Atoi(s)
		length = time.Duration(n) * time.Second
	} else if m := strongDuration.FindStringSubmatch(r.get("duration")); m != nil {
		h, _ := strconv.Atoi(m[1])
		mi, _ := strconv.Atoi(m[2])
		se, _ := strconv.Atoi(m[3])
		length = time.Duration(h)*time.Hour + time.Duration(mi)*time.Minute + time.Duration(se)*time.Second
	}
	w := domain.ImportedWorkout{Title: r.get("workout name"), Notes: r.get("workout notes"), StartedAt: start.UTC(), EndedAt: start.Add(length).UTC()}
	set := domain.WorkoutSet{Type: domain.SetNormal}
	switch order := r.get("set order"); order {
	case "W":
		set.Type = domain.SetWarmup
	case "D":
		set.Type = domain.SetDrop
	case "F":
		set.Type = domain.SetFailure
	default:
		if order == "" || strings.Trim(order, "0123456789") != "" {
			return "", w, "", set, false, nil // "Rest Timer", "Note": not a set
		}
	}
	// Newer exports name the unit; the bare "Weight" column is in the app's.
	kg, lb := "weight (kg)", "weight (lbs)"
	if unit == domain.UnitLb {
		lb = "weight"
		if r.has("weight (lbs)") {
			lb = "weight (lbs)"
		}
	}
	set.WeightG, err = weight(r, kg, lb, "weight")
	if err == nil {
		set.Reps, err = integer(r.get("reps"))
	}
	if err == nil {
		set.DurationS, err = integer(r.get("seconds"))
	}
	if err == nil {
		// shortcut: Strong's bare "Distance" follows the app's setting, guessed from the unit (km or miles).
		km, mi := "distance", ""
		if unit == domain.UnitLb {
			km, mi = "", "distance"
		}
		set.DistanceM, err = distance(r, km, mi, "distance (meters)", "distance (m)")
	}
	set.RPE = rpe(r.get("rpe"))
	key := r.get("date") + "\x00" + r.get("workout name")
	return key, w, r.get("exercise name"), set, err == nil, err
}

// number reads a decimal, with a point or a comma; "" and 0 are no value.
func number(s string) (float64, bool, error) {
	if s == "" {
		return 0, false, nil
	}
	v, err := strconv.ParseFloat(strings.Replace(s, ",", ".", 1), 64)
	if err != nil || v < 0 || math.IsInf(v, 0) || math.IsNaN(v) {
		return 0, false, fmt.Errorf("%q is not a number", s)
	}
	return v, v > 0, nil
}

func scaled(s string, by float64) (*int, error) {
	v, ok, err := number(s)
	if !ok || err != nil {
		return nil, err
	}
	n := int(math.Round(v * by))
	return &n, nil
}

func integer(s string) (*int, error) { return scaled(s, 1) }

// weight reads grams from the first column present: kilograms, pounds, or
// kilograms again (a column whose unit isn't stated).
func weight(r row, kg, lb, plain string) (*int, error) {
	switch {
	case kg != "" && r.has(kg):
		return scaled(r.get(kg), 1000)
	case lb != "" && r.has(lb):
		return scaled(r.get(lb), gramsPerLb)
	case plain != "" && r.has(plain):
		return scaled(r.get(plain), 1000)
	}
	return nil, nil
}

func distance(r row, km, mi, m, m2 string) (*int, error) {
	switch {
	case km != "" && r.has(km):
		return scaled(r.get(km), 1000)
	case mi != "" && r.has(mi):
		return scaled(r.get(mi), 1609.344)
	case r.has(m):
		return scaled(r.get(m), 1)
	case r.has(m2):
		return scaled(r.get(m2), 1)
	}
	return nil, nil
}

// rpe keeps an RPE the app can hold (6 to 10 by halves), as tenths.
func rpe(s string) *domain.Tenths {
	v, ok, err := number(s)
	if !ok || err != nil {
		return nil
	}
	t := domain.Tenths(math.Round(v * 10))
	if t < 60 || t > 100 || t%5 != 0 {
		return nil
	}
	return &t
}
