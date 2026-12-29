// Package exports hands users all their data: their workouts as a Hevy CSV
// other apps import, or everything as JSON.
package exports

import (
	"context"
	"io"
	"time"

	"github.com/kipit-labs/kipitfit/internal/domain"
	"github.com/kipit-labs/kipitfit/internal/usecase/exercises"
	"github.com/kipit-labs/kipitfit/internal/usecase/measurements"
	"github.com/kipit-labs/kipitfit/internal/usecase/programs"
	"github.com/kipit-labs/kipitfit/internal/usecase/routines"
)

type Service struct {
	history      domain.WorkoutRepository
	writer       domain.WorkoutFileWriter
	exercises    *exercises.Service
	routines     *routines.Service
	programs     *programs.Service
	measurements *measurements.Service
}

func NewService(history domain.WorkoutRepository, writer domain.WorkoutFileWriter, ex *exercises.Service,
	rt *routines.Service, pr *programs.Service, ms *measurements.Service,
) *Service {
	return &Service{history: history, writer: writer, exercises: ex, routines: rt, programs: pr, measurements: ms}
}

// workouts is all of me's workouts, oldest first, each exercise with its
// details (an archived one too).
func (s *Service) workouts(ctx context.Context, me domain.User) ([]domain.Workout, error) {
	ws, err := s.history.WorkoutsSince(ctx, me.ID, time.Time{})
	if err != nil {
		return nil, err
	}
	list, err := s.exercises.ListExercises(ctx, me)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]domain.Exercise, len(list))
	for _, e := range list {
		byID[e.ID] = e
	}
	for i := range ws {
		for j := range ws[i].Exercises {
			we := &ws[i].Exercises[j]
			e, ok := byID[we.ExerciseID]
			if !ok {
				if e, err = s.exercises.GetExercise(ctx, me, we.ExerciseID); err != nil {
					return nil, err
				}
				byID[e.ID] = e
			}
			we.Exercise = &e
		}
	}
	return ws, nil
}

// CSV writes me's workouts as a Hevy export, times in loc.
func (s *Service) CSV(ctx context.Context, me domain.User, out io.Writer, loc *time.Location) error {
	ws, err := s.workouts(ctx, me)
	if err != nil {
		return err
	}
	file := make([]domain.ImportedWorkout, len(ws))
	for i, w := range ws {
		file[i] = domain.ImportedWorkout{Title: w.Title, Notes: w.Notes, StartedAt: w.StartedAt, EndedAt: w.EndedAt}
		for _, we := range w.Exercises {
			file[i].Exercises = append(file[i].Exercises, domain.ImportedExercise{Name: we.Exercise.Name, Superset: we.Superset, Notes: we.Notes, Sets: we.Sets})
		}
	}
	return s.writer.WriteWorkouts(out, file, loc)
}

// Data is everything kipitfit keeps of a user, but their password and sessions.
type Data struct {
	ExportedAt time.Time         `json:"exportedAt"`
	Account    domain.User       `json:"account"`
	Exercises  []domain.Exercise `json:"exercises"` // their own
	// Steps are those they set for suggested weights, in grams, by exercise id.
	Steps        map[string]int       `json:"exerciseSteps"`
	Routines     routines.Routines    `json:"routines"`
	Programs     []domain.Program     `json:"programs"`
	Workouts     []domain.Workout     `json:"workouts"`
	Measurements []domain.Measurement `json:"measurements"`
}

func (s *Service) JSON(ctx context.Context, me domain.User) (Data, error) {
	d := Data{ExportedAt: time.Now().UTC(), Account: me, Exercises: []domain.Exercise{}, Workouts: []domain.Workout{}, Measurements: []domain.Measurement{}}
	ws, err := s.workouts(ctx, me)
	if err != nil {
		return Data{}, err
	}
	d.Workouts = append(d.Workouts, ws...)
	list, err := s.exercises.ListExercises(ctx, me)
	if err != nil {
		return Data{}, err
	}
	for _, e := range list {
		if e.Custom {
			d.Exercises = append(d.Exercises, e)
		}
	}
	if d.Steps, err = s.exercises.Steps(ctx, me); err != nil {
		return Data{}, err
	}
	if d.Routines, err = s.routines.ListRoutines(ctx, me); err != nil {
		return Data{}, err
	}
	if d.Programs, err = s.programs.List(ctx, me); err != nil {
		return Data{}, err
	}
	ms, err := s.measurements.List(ctx, me)
	d.Measurements = append(d.Measurements, ms...)
	return d, err
}
