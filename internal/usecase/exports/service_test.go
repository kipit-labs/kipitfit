package exports

import (
	"bytes"
	"context"
	"io"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/accounts"

	"github.com/kipit-labs/kipitfit/internal/domain"
	"github.com/kipit-labs/kipitfit/internal/usecase/exercises"
	"github.com/kipit-labs/kipitfit/internal/usecase/measurements"
	"github.com/kipit-labs/kipitfit/internal/usecase/programs"
	"github.com/kipit-labs/kipitfit/internal/usecase/routines"
)

func ptr[T any](v T) *T { return &v }

type fakeWorkouts struct {
	domain.WorkoutRepository
	ws []domain.Workout
}

func (f fakeWorkouts) WorkoutsSince(_ context.Context, userID string, _ time.Time) ([]domain.Workout, error) {
	var out []domain.Workout
	for _, w := range f.ws {
		if w.UserID == userID {
			out = append(out, w)
		}
	}
	return out, nil
}

// fakeExercises lists the library and custom ones; archived ones are only got.
type fakeExercises struct {
	domain.ExerciseRepository
	list     []domain.Exercise
	archived domain.Exercise
}

func (f fakeExercises) ListExercises(context.Context, string) ([]domain.Exercise, error) {
	return f.list, nil
}

func (f fakeExercises) GetExercise(_ context.Context, id string) (domain.Exercise, error) {
	if id == f.archived.ID {
		return f.archived, nil
	}
	return domain.Exercise{}, domain.ErrNotFound
}

func (f fakeExercises) ExerciseSteps(context.Context, string) (map[string]int, error) {
	return map[string]int{"bench": 2500}, nil
}

type fakeRoutines struct{ domain.RoutineRepository }

func (fakeRoutines) ListFolders(context.Context, string) ([]domain.Folder, error) {
	return []domain.Folder{{ID: "f", Name: "Split"}}, nil
}

func (fakeRoutines) ListRoutines(context.Context, string) ([]domain.Routine, error) {
	return []domain.Routine{{ID: "r", Name: "Push"}}, nil
}

type fakePrograms struct{ domain.ProgramRepository }

func (fakePrograms) ListPrograms(context.Context, string) ([]domain.Program, error) {
	return []domain.Program{{ID: "p", Name: "Strength"}}, nil
}

type fakeMeasures struct{ domain.MeasurementRepository }

func (fakeMeasures) ListMeasurements(context.Context, string) ([]domain.Measurement, error) {
	return []domain.Measurement{{ID: "m", Kind: domain.MeasureWeight, Value: 80_000}}, nil
}

// fakeWriter keeps what it was asked to write.
type fakeWriter struct {
	got []domain.ImportedWorkout
	loc *time.Location
}

func (f *fakeWriter) WriteWorkouts(w io.Writer, ws []domain.ImportedWorkout, loc *time.Location) error {
	f.got, f.loc = ws, loc
	_, err := io.WriteString(w, "csv")
	return err
}

func newService(w *fakeWriter) (*Service, domain.User) {
	me := domain.User{Account: accounts.Account{ID: "me", Name: "Me"}}
	day := time.Date(2026, 11, 20, 17, 0, 0, 0, time.UTC)
	ws := fakeWorkouts{ws: []domain.Workout{
		{ID: "w1", UserID: "me", Title: "Push", StartedAt: day, EndedAt: day.Add(time.Hour), Exercises: []domain.WorkoutExercise{
			{ExerciseID: "bench", Superset: "A", Notes: "Grip", Sets: []domain.WorkoutSet{{Type: domain.SetNormal, WeightG: ptr(100_000), Reps: ptr(5)}}},
			{ExerciseID: "old", Sets: []domain.WorkoutSet{{Type: domain.SetNormal, Reps: ptr(10)}}},
		}},
		{ID: "w2", UserID: "someone", Title: "Theirs"},
	}}
	ex := exercises.NewService(fakeExercises{
		list:     []domain.Exercise{{ID: "bench", Name: "Bench Press"}, {ID: "mine", Name: "Mine", Custom: true}},
		archived: domain.Exercise{ID: "old", Name: "Old Curl", Custom: true, OwnerID: "me", Archived: true},
	})
	rt := routines.NewService(fakeRoutines{}, ex, nil)
	return NewService(ws, w, ex, rt, programs.NewService(fakePrograms{}, rt), measurements.NewService(fakeMeasures{})), me
}

func TestCSV(t *testing.T) {
	w := &fakeWriter{}
	s, me := newService(w)
	var out bytes.Buffer
	if err := s.CSV(context.Background(), me, &out, time.UTC); err != nil || out.String() != "csv" || w.loc != time.UTC {
		t.Fatalf("csv = %q, %v", out.String(), err)
	}
	if len(w.got) != 1 || w.got[0].Title != "Push" || len(w.got[0].Exercises) != 2 {
		t.Fatalf("wrote %+v", w.got)
	}
	// An archived exercise keeps its name in the export.
	if b, old := w.got[0].Exercises[0], w.got[0].Exercises[1]; b.Name != "Bench Press" || b.Superset != "A" || b.Notes != "Grip" ||
		*b.Sets[0].WeightG != 100_000 || old.Name != "Old Curl" {
		t.Errorf("exercises = %+v", w.got[0].Exercises)
	}
}

func TestJSON(t *testing.T) {
	s, me := newService(&fakeWriter{})
	d, err := s.JSON(context.Background(), me)
	if err != nil {
		t.Fatal(err)
	}
	if d.Account.ID != "me" || d.ExportedAt.IsZero() || len(d.Exercises) != 1 || d.Exercises[0].ID != "mine" || d.Steps["bench"] != 2500 ||
		len(d.Routines.Routines) != 1 || len(d.Routines.Folders) != 1 || len(d.Measurements) != 1 || len(d.Programs) != 1 || len(d.Workouts) != 1 ||
		d.Workouts[0].Exercises[1].Exercise.Name != "Old Curl" {
		t.Errorf("data = %+v", d)
	}
}
