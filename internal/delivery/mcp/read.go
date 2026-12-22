package mcp

import (
	"context"
	"slices"
	"strings"
	"unicode"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"golang.org/x/text/unicode/norm"

	"github.com/kipit-labs/kipitfit/internal/domain"
	"github.com/kipit-labs/kipitfit/internal/usecase/records"
)

const (
	maxFound         = 50
	sessionsPage     = 30
	measurementsPage = 100
)

func (t *tools) addReads(srv *mcp.Server) {
	no := false
	reads := func(name, title, description string) *mcp.Tool {
		return &mcp.Tool{Name: name, Title: title, Description: description,
			Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, OpenWorldHint: &no}}
	}
	add(t, srv, reads("list_workouts", "List workouts",
		"The person's finished workouts, newest first, 20 a page, each with its exercises' names and how many sets."), t.listWorkouts)
	add(t, srv, reads("get_workout", "Read a workout", "One of the person's workouts: every set, and the records it beat."), t.getWorkout)
	add(t, srv, reads("search_exercises", "Search exercises",
		"Finds exercises of the library and the person's own, with their ids: at most 50, so narrow the search when total is more."), t.searchExercises)
	add(t, srv, reads("list_routines", "List routines", "The person's routines in their order, and the folders some are in."), t.listRoutines)
	add(t, srv, reads("get_routine", "Read a routine", "A routine: its exercises with every target set, rest and note."), t.getRoutine)
	add(t, srv, reads("get_exercise_progress", "Read an exercise's progress",
		"The person's records on an exercise, the heaviest weight for 1 to 12 reps, and the workouts they did it in, newest first, 30 a page."), t.progress)
	add(t, srv, reads("list_measurements", "List body measurements",
		"The person's bodyweight, body fat and lengths, newest first, 100 a page."), t.listMeasurements)
}

type pageIn struct {
	After string `json:"after,omitempty" jsonschema:"the next of the page before, for the page after it"`
}

type idIn struct {
	ID string `json:"id"`
}

type workoutExercise struct {
	ExerciseID string `json:"exerciseId"`
	Name       string `json:"name"`
	Sets       int    `json:"sets" jsonschema:"how many, warm-ups included"`
}

type workoutSummary struct {
	ID        string            `json:"id"`
	Title     string            `json:"title"`
	StartedAt string            `json:"startedAt"`
	EndedAt   string            `json:"endedAt"`
	VolumeKg  float64           `json:"volumeKg" jsonschema:"weight times reps over its working sets"`
	Exercises []workoutExercise `json:"exercises"`
}

type workoutsOut struct {
	Unit     domain.Unit      `json:"unit" jsonschema:"kg or lb: the one the person uses; weights here are in kg"`
	Workouts []workoutSummary `json:"workouts"`
	Next     string           `json:"next,omitempty" jsonschema:"there are more: pass it as after"`
}

func (t *tools) listWorkouts(ctx context.Context, me domain.User, in pageIn) (workoutsOut, error) {
	p, err := t.Workouts.ListWorkouts(ctx, me, in.After)
	if err != nil {
		return workoutsOut{}, err
	}
	out := workoutsOut{Unit: me.Unit, Workouts: make([]workoutSummary, len(p.Workouts)), Next: p.Next}
	for i, w := range p.Workouts {
		s := workoutSummary{ID: w.ID, Title: w.Title, StartedAt: at(w.StartedAt), EndedAt: at(w.EndedAt), VolumeKg: kg(w.VolumeG), Exercises: []workoutExercise{}}
		for _, e := range w.Exercises {
			s.Exercises = append(s.Exercises, workoutExercise{ExerciseID: e.ExerciseID, Name: nameOf(e.Exercise), Sets: len(e.Sets)})
		}
		out.Workouts[i] = s
	}
	return out, nil
}

func nameOf(e *domain.Exercise) string {
	if e == nil {
		return ""
	}
	return e.Name
}

type loggedSet struct {
	Type      domain.SetType `json:"type" jsonschema:"normal, warmup, drop or failure"`
	WeightKg  *float64       `json:"weightKg,omitempty" jsonschema:"added to the bodyweight for a weighted_bodyweight exercise, taken off it for an assisted_bodyweight one"`
	Reps      *int           `json:"reps,omitempty"`
	RPE       *float64       `json:"rpe,omitempty" jsonschema:"how hard it felt, 6 to 10"`
	DurationS *int           `json:"durationS,omitempty"`
	DistanceM *int           `json:"distanceM,omitempty"`
}

func setsOf(sets []domain.WorkoutSet) []loggedSet {
	out := make([]loggedSet, len(sets))
	for i, s := range sets {
		out[i] = loggedSet{Type: s.Type, WeightKg: kgOf(s.WeightG), Reps: s.Reps, DurationS: s.DurationS, DistanceM: s.DistanceM}
		if s.RPE != nil {
			rpe := float64(*s.RPE) / 10
			out[i].RPE = &rpe
		}
	}
	return out
}

type record struct {
	ExerciseID string             `json:"exerciseId,omitempty"`
	Kind       records.RecordKind `json:"kind" jsonschema:"e1rm is the estimated one-rep max, set_volume and session_volume weight times reps in a set and a workout"`
	Value      float64            `json:"value"`
	Unit       string             `json:"unit" jsonschema:"of value and previous: kg, reps, s or m"`
	Previous   float64            `json:"previous,omitempty" jsonschema:"the best it beat"`
	WorkoutID  string             `json:"workoutId"`
	StartedAt  string             `json:"startedAt" jsonschema:"the workout's"`
	WeightKg   *float64           `json:"weightKg,omitempty" jsonschema:"the set's"`
	Reps       *int               `json:"reps,omitempty" jsonschema:"the set's"`
}

// valueOf is a record kind's value in the unit agents read it in.
func valueOf(k records.RecordKind, v int) (float64, string) {
	switch k {
	case records.RecordReps, records.RecordSessionReps:
		return float64(v), "reps"
	case records.RecordDuration:
		return float64(v), "s"
	case records.RecordDistance:
		return float64(v), "m"
	}
	return kg(v), "kg"
}

func recordsOf(rs []records.Record) []record {
	out := make([]record, len(rs))
	for i, r := range rs {
		v, unit := valueOf(r.Kind, r.Value)
		previous, _ := valueOf(r.Kind, r.Previous)
		out[i] = record{ExerciseID: r.ExerciseID, Kind: r.Kind, Value: v, Unit: unit, Previous: previous, WorkoutID: r.WorkoutID,
			StartedAt: at(r.StartedAt), WeightKg: kgOf(r.WeightG), Reps: r.Reps}
	}
	return out
}

type loggedExercise struct {
	ExerciseID string      `json:"exerciseId"`
	Name       string      `json:"name"`
	Superset   string      `json:"superset,omitempty" jsonschema:"the letter its superset's exercises share"`
	Notes      string      `json:"notes,omitempty"`
	Sets       []loggedSet `json:"sets"`
}

type workoutOut struct {
	ID        string           `json:"id"`
	RoutineID string           `json:"routineId,omitempty" jsonschema:"the routine it started from"`
	Title     string           `json:"title"`
	Notes     string           `json:"notes,omitempty"`
	StartedAt string           `json:"startedAt"`
	EndedAt   string           `json:"endedAt"`
	Unit      domain.Unit      `json:"unit" jsonschema:"kg or lb: the one the person uses; weights here are in kg"`
	VolumeKg  float64          `json:"volumeKg" jsonschema:"weight times reps over its working sets"`
	Exercises []loggedExercise `json:"exercises"`
	Records   []record         `json:"records" jsonschema:"those it beat that day"`
}

func (t *tools) getWorkout(ctx context.Context, me domain.User, in idIn) (workoutOut, error) {
	w, err := t.Workouts.GetWorkout(ctx, me, in.ID)
	if err != nil {
		return workoutOut{}, missing(err, noWorkout)
	}
	if w.UserID != me.ID { // one shared with the person: agents only get the person's own
		return workoutOut{}, noWorkout
	}
	out := workoutOut{ID: w.ID, RoutineID: w.RoutineID, Title: w.Title, Notes: w.Notes, StartedAt: at(w.StartedAt), EndedAt: at(w.EndedAt),
		Unit: me.Unit, VolumeKg: kg(w.VolumeG), Exercises: []loggedExercise{}, Records: recordsOf(w.Records)}
	for _, e := range w.Exercises {
		out.Exercises = append(out.Exercises, loggedExercise{ExerciseID: e.ExerciseID, Name: nameOf(e.Exercise), Superset: e.Superset,
			Notes: e.Notes, Sets: setsOf(e.Sets)})
	}
	return out, nil
}

type searchIn struct {
	Query     string `json:"query,omitempty" jsonschema:"words of its name (English or French), muscle or equipment, all of which must match"`
	Muscle    string `json:"muscle,omitempty" jsonschema:"a primary muscle: abdominals, abductors, adductors, biceps, calves, chest, forearms, glutes, hamstrings, hip_flexors, lats, lower_back, middle_back, neck, quadriceps, shoulders, traps or triceps"`
	Equipment string `json:"equipment,omitempty" jsonschema:"barbell, dumbbell, kettlebells, machine, cable, ez_curl_bar, bands, medicine_ball, exercise_ball, foam_roll, body_only, other or none"`
}

type exercise struct {
	ID               string      `json:"id"`
	Name             string      `json:"name"`
	NameFr           string      `json:"nameFr,omitempty" jsonschema:"its French name"`
	Kind             domain.Kind `json:"kind" jsonschema:"what a set of it takes: weight_reps, weighted_bodyweight and assisted_bodyweight a weight and reps; reps_only reps; duration a duration; distance_duration a distance and a duration"`
	Equipment        string      `json:"equipment"`
	PrimaryMuscles   []string    `json:"primaryMuscles"`
	SecondaryMuscles []string    `json:"secondaryMuscles"`
	Custom           bool        `json:"custom,omitempty" jsonschema:"the person made it"`
}

type exercisesOut struct {
	Exercises []exercise `json:"exercises"`
	Total     int        `json:"total" jsonschema:"how many match"`
}

func (t *tools) searchExercises(ctx context.Context, me domain.User, in searchIn) (exercisesOut, error) {
	if in.Muscle != "" && !slices.Contains(domain.Muscles, in.Muscle) || in.Equipment != "" && !slices.Contains(domain.Equipment, in.Equipment) {
		return exercisesOut{}, inputError("unknown muscle or equipment: take one the tool's input lists")
	}
	all, err := t.Exercises.ListExercises(ctx, me)
	if err != nil {
		return exercisesOut{}, err
	}
	words := strings.Fields(fold(in.Query))
	out := exercisesOut{Exercises: []exercise{}}
	for _, e := range all {
		if in.Muscle != "" && !slices.Contains(e.PrimaryMuscles, in.Muscle) || in.Equipment != "" && e.Equipment != in.Equipment {
			continue
		}
		text := fold(strings.Join(append([]string{e.Name, e.NameFr, e.Equipment}, e.PrimaryMuscles...), " "))
		if slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(text, w) }) {
			continue
		}
		if out.Total++; out.Total <= maxFound {
			out.Exercises = append(out.Exercises, exercise{ID: e.ID, Name: e.Name, NameFr: e.NameFr, Kind: e.Kind, Equipment: e.Equipment,
				PrimaryMuscles: e.PrimaryMuscles, SecondaryMuscles: e.SecondaryMuscles, Custom: e.Custom})
		}
	}
	return out, nil
}

// fold is s in lower case, without accents, a key's words apart: the app's own search (web/src/lib/exercises.ts).
func fold(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case unicode.Is(unicode.Mn, r):
			return -1
		case r == '_':
			return ' '
		}
		return unicode.ToLower(r)
	}, norm.NFD.String(s))
}

type progressIn struct {
	ID string `json:"id" jsonschema:"the exercise's, from search_exercises, a workout or a routine"`
	pageIn
}

type repRecord struct {
	Reps      int     `json:"reps" jsonschema:"at least this many"`
	WeightKg  float64 `json:"weightKg"`
	WorkoutID string  `json:"workoutId"`
	StartedAt string  `json:"startedAt"`
}

type session struct {
	WorkoutID string      `json:"workoutId"`
	Title     string      `json:"title"`
	StartedAt string      `json:"startedAt"`
	Sets      []loggedSet `json:"sets"`
	E1RMKg    float64     `json:"e1rmKg,omitempty" jsonschema:"the best estimated one-rep max of the workout"`
}

type progressOut struct {
	Name       string      `json:"name"`
	Kind       domain.Kind `json:"kind"`
	Unit       domain.Unit `json:"unit" jsonschema:"kg or lb: the one the person uses; weights here are in kg"`
	Records    []record    `json:"records" jsonschema:"the best ever of each kind"`
	RepRecords []repRecord `json:"repRecords"`
	Sessions   []session   `json:"sessions" jsonschema:"newest first"`
	Next       string      `json:"next,omitempty" jsonschema:"there are more sessions: pass it as after"`
}

func (t *tools) progress(ctx context.Context, me domain.User, in progressIn) (progressOut, error) {
	e, err := t.Exercises.GetExercise(ctx, me, in.ID)
	if err != nil {
		return progressOut{}, missing(err, noExercise)
	}
	p, err := t.Records.ExerciseProgress(ctx, me, in.ID)
	if err != nil {
		return progressOut{}, err
	}
	page, next, err := pageOf(p.Sessions, func(s records.Session) string { return s.WorkoutID }, in.After, sessionsPage)
	if err != nil {
		return progressOut{}, err
	}
	out := progressOut{Name: e.Name, Kind: e.Kind, Unit: me.Unit, Records: recordsOf(p.Records), RepRecords: []repRecord{}, Sessions: []session{}, Next: next}
	for _, r := range p.RepRecords {
		out.RepRecords = append(out.RepRecords, repRecord{Reps: r.Reps, WeightKg: kg(r.WeightG), WorkoutID: r.WorkoutID, StartedAt: at(r.StartedAt)})
	}
	for _, s := range page {
		out.Sessions = append(out.Sessions, session{WorkoutID: s.WorkoutID, Title: s.Title, StartedAt: at(s.StartedAt), Sets: setsOf(s.Sets),
			E1RMKg: kg(s.Best[records.RecordE1RM])})
	}
	return out, nil
}
