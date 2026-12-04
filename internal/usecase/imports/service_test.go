package imports

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/social"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

var day = time.Date(2026, 11, 20, 17, 0, 0, 0, time.UTC)

func set(weightG, reps int) domain.WorkoutSet {
	return domain.WorkoutSet{Type: domain.SetNormal, WeightG: ptr(weightG), Reps: ptr(reps)}
}

func file() domain.WorkoutFile {
	return domain.WorkoutFile{Source: domain.SourceHevy, Workouts: []domain.ImportedWorkout{
		{Title: "Push", StartedAt: day, EndedAt: day.Add(time.Hour), Exercises: []domain.ImportedExercise{
			{Name: "Bench Press (Barbell)", Sets: []domain.WorkoutSet{set(100_000, 5), set(100_000, 5)}},
			{Name: "Pull Ups", Sets: []domain.WorkoutSet{{Type: domain.SetNormal, Reps: ptr(10)}}},
			{Name: "Zercher Carry", Sets: []domain.WorkoutSet{{Type: domain.SetNormal, DistanceM: ptr(40), DurationS: ptr(30)}}},
		}},
		{Title: "Core", StartedAt: day.AddDate(0, 0, 1), EndedAt: day.AddDate(0, 0, 1).Add(time.Hour), Exercises: []domain.ImportedExercise{
			{Name: "plank", Sets: []domain.WorkoutSet{{Type: domain.SetNormal, DurationS: ptr(60), WeightG: ptr(10_000)}}},
		}},
	}}
}

// The preview matches each name and counts what's new.
func TestPreview(t *testing.T) {
	ctx := context.Background()
	e := newEnv()
	e.parser.file = file()
	p, err := e.Preview(ctx, e.me, File{Unit: domain.UnitLb, Loc: time.UTC})
	if err != nil {
		t.Fatal(err)
	}
	if e.parser.unit != domain.UnitLb || p.Source != domain.SourceHevy || p.Workouts != 2 || p.New != 2 || len(p.Exercises) != 4 {
		t.Fatalf("preview = %+v", p)
	}
	want := []struct {
		name, id string
		sets     int
		kind     domain.Kind
	}{
		{"Bench Press (Barbell)", "bench", 2, domain.KindWeightReps}, // the words, reordered
		{"Pull Ups", "pullup", 1, domain.KindWeightedBodyweight},     // punctuation and plural
		{"Zercher Carry", "", 1, domain.KindDistanceDuration},        // nothing alike: new, kind from its sets
		{"plank", "plank", 1, domain.KindDuration},                   // the name, any case
	}
	for i, w := range want {
		m := p.Exercises[i]
		if m.Name != w.name || m.Sets != w.sets || m.Kind != w.kind || (w.id == "") != (m.Exercise == nil) || (m.Exercise != nil && m.Exercise.ID != w.id) {
			t.Errorf("match %d = %+v, want %+v", i, m, w)
		}
	}
}

// An import saves the workouts with their sets fitted to their exercises,
// creates what has no match, remembers the choices, and skips a second time.
func TestImport(t *testing.T) {
	ctx := context.Background()
	e := newEnv()
	e.parser.file = file()
	res, err := e.Import(ctx, e.me, File{}, map[string]string{"Pull Ups": "squat"})
	if err != nil {
		t.Fatal(err)
	}
	if res != (Result{Imported: 2, Exercises: 1}) {
		t.Fatalf("result = %+v", res)
	}
	if e.parser.unit != domain.UnitKg || e.parser.loc != time.UTC {
		t.Errorf("parsed in %v, %v", e.parser.unit, e.parser.loc)
	}
	push, core := e.history.saved[0], e.history.saved[1]
	if push.UserID != "me" || push.Title != "Push" || push.Visibility != social.VisibilityPrivate || len(push.Exercises) != 3 {
		t.Fatalf("push = %+v", push)
	}
	// Picked as a squat: a reps-only set gets a weight of 0.
	if we := push.Exercises[1]; we.ExerciseID != "squat" || *we.Sets[0].WeightG != 0 || *we.Sets[0].Reps != 10 {
		t.Errorf("pull ups = %+v", we)
	}
	carry := e.ex.list[len(e.ex.list)-1]
	if carry.Name != "Zercher Carry" || carry.Kind != domain.KindDistanceDuration || !carry.Custom || push.Exercises[2].ExerciseID != carry.ID {
		t.Errorf("carry = %+v", carry)
	}
	// A plank takes no weight.
	if s := core.Exercises[0].Sets[0]; s.WeightG != nil || *s.DurationS != 60 {
		t.Errorf("plank = %+v", s)
	}
	if got := e.mappings.byUser["me"]; got["Pull Ups"] != "squat" || got["Zercher Carry"] != carry.ID || got["plank"] != "plank" {
		t.Errorf("mappings = %v", got)
	}

	// Again: nothing new, the remembered pick holds, no second carry.
	p, _ := e.Preview(ctx, e.me, File{})
	if p.New != 0 || p.Exercises[1].Exercise.ID != "squat" || p.Exercises[2].Exercise.ID != carry.ID {
		t.Errorf("second preview = %+v", p)
	}
	if res, _ := e.Import(ctx, e.me, File{}, nil); res != (Result{Skipped: 2}) {
		t.Errorf("second import = %+v", res)
	}
}

// Picking "new" for a name makes an exercise, or reuses the one of that name.
func TestImportNew(t *testing.T) {
	ctx := context.Background()
	e := newEnv()
	e.parser.file = file()
	e.parser.file.Workouts = e.parser.file.Workouts[1:]
	if _, err := e.Import(ctx, e.me, File{}, map[string]string{"plank": ""}); err != nil {
		t.Fatal(err)
	}
	made := e.ex.list[len(e.ex.list)-1]
	if made.Name != "plank" || !made.Custom || made.Kind != domain.KindDuration || made.PrimaryMuscles[0] != "abdominals" {
		t.Errorf("made = %+v", made)
	}
	e.history.saved = nil
	if res, err := e.Import(ctx, e.me, File{}, map[string]string{"plank": ""}); err != nil || res.Exercises != 0 {
		t.Errorf("again = %+v, %v", res, err)
	}
}

func TestImportLimits(t *testing.T) {
	ctx := context.Background()
	e := newEnv()
	long := make([]domain.WorkoutSet, domain.MaxSets+5)
	for i := range long {
		long[i] = set(2_000_000, 5)
	}
	notes := string(make([]rune, domain.MaxNotes+10))
	e.parser.file = domain.WorkoutFile{Workouts: []domain.ImportedWorkout{
		// No title, a phone left running for two days, too many sets.
		{StartedAt: day, EndedAt: day.Add(48 * time.Hour), Notes: notes, Exercises: []domain.ImportedExercise{{Name: "Barbell Squat", Sets: long}}},
		// Nothing the exercise takes: not a workout.
		{Title: "Empty", StartedAt: day.Add(time.Hour), EndedAt: day.Add(2 * time.Hour), Exercises: []domain.ImportedExercise{
			{Name: "Barbell Squat", Sets: []domain.WorkoutSet{{Type: domain.SetNormal, DurationS: ptr(60)}}},
		}},
	}}
	res, err := e.Import(ctx, e.me, File{}, nil)
	if err != nil || res != (Result{Imported: 1, Skipped: 1}) {
		t.Fatalf("result = %+v, %v", res, err)
	}
	w := e.history.saved[0]
	if w.Title != "2026-11-20" || !w.EndedAt.Equal(w.StartedAt) || len(w.Exercises[0].Sets) != domain.MaxSets ||
		*w.Exercises[0].Sets[0].WeightG != domain.MaxWeightG {
		t.Errorf("workout = %+v", w)
	}
}

func TestImportErrors(t *testing.T) {
	ctx := context.Background()
	e := newEnv()
	if _, err := e.Preview(ctx, e.me, File{}); !errors.Is(err, ErrImportEmpty) {
		t.Errorf("empty: %v", err)
	}
	e.parser.file = file()
	if _, err := e.Import(ctx, e.me, File{}, map[string]string{"plank": "nope"}); !domain.IsKind(err, domain.ErrNotFound) {
		t.Errorf("unknown pick: %v", err)
	}
	if len(e.history.saved) != 0 {
		t.Error("saved before the picks were checked")
	}
}

// The library qualifies its variants after " - ": "Bench Press (Barbell)" is
// the flat bench, not a decline one sharing more of its words.
func TestMatchQualified(t *testing.T) {
	m := newMatcher([]domain.Exercise{
		{ID: "decline", Name: "Decline Barbell Bench Press"},
		{ID: "flat", Name: "Barbell Bench Press - Medium Grip"},
		{ID: "wide", Name: "Wide-Grip Barbell Bench Press"},
		{ID: "deadlift", Name: "Barbell Deadlift", NameFr: "Soulevé de terre à la barre"},
		{ID: "rdl", Name: "Romanian Deadlift"},
		{ID: "scapular", Name: "Scapular Pull-Up"},
		{ID: "pullups", Name: "Pullups"},
		{ID: "incline-barbell", Name: "Barbell Incline Bench Press - Medium Grip"},
		{ID: "incline-dumbbell", Name: "Incline Dumbbell Press"},
		{ID: "leg-press", Name: "Leg Press"},
		{ID: "smith-press", Name: "Smith Machine Leg Press"},
		{ID: "row", Name: "Seated Cable Rows"},
		{ID: "band-raise", Name: "Lateral Raise - With Bands"},
		{ID: "side-raise", Name: "Side Lateral Raise"},
	}, nil)
	for name, want := range map[string]string{
		"Romanian Deadlift (Barbell)":       "rdl",              // the equipment counts less than the lift
		"Pull Up":                           "pullups",          // the same words, spaced otherwise
		"Deadlift (Barbell)":                "deadlift",         // the same words, reordered
		"Incline Bench Press (Dumbbell)":    "incline-dumbbell", // not another equipment's
		"Leg Press (Machine)":               "leg-press",        // "machine" says little
		"Seated Cable Row - V Grip (Cable)": "row",              // its qualifier optional
		"Soulevé de terre à la barre":       "deadlift",         // a French export
		"Soulevé de terre (Barre)":          "deadlift",
	} {
		if e, ok := m.match(name); !ok || e.ID != want {
			t.Errorf("%s matched %+v", name, e)
		}
	}
	if e, ok := m.match("Bench Press (Barbell)"); !ok || e.ID != "flat" {
		t.Errorf("matched %+v", e)
	}
	// The bands' qualifier still names them: better a new exercise than those.
	if e, ok := m.match("Lateral Raise (Dumbbell)"); ok && e.ID == "band-raise" {
		t.Error("a dumbbell raise matched the bands one")
	}
	if _, ok := m.match("Sled Drag"); ok {
		t.Error("matched nothing alike")
	}
}

func TestGuessKind(t *testing.T) {
	for want, sets := range map[domain.Kind][]domain.WorkoutSet{
		domain.KindWeightReps:       {{Reps: ptr(5)}, {WeightG: ptr(20_000), Reps: ptr(5)}},
		domain.KindRepsOnly:         {{Reps: ptr(10)}},
		domain.KindDuration:         {{DurationS: ptr(60)}},
		domain.KindDistanceDuration: {{DistanceM: ptr(400), DurationS: ptr(90)}},
	} {
		if got := guessKind(sets); got != want {
			t.Errorf("%+v: %s, want %s", sets, got, want)
		}
	}
	if got := guessKind(nil); got != domain.KindWeightReps {
		t.Errorf("no sets: %s", got)
	}
}
