package routines

import (
	"cmp"
	"context"
	"strings"

	"github.com/kipit-labs/kipitfit/internal/domain"
	"github.com/kipit-labs/kipitfit/internal/usecase/exercises"
)

// SaveWorkout makes a new routine of me's from a workout me may see, theirs or a friend's, named name or else the
// workout's title.
func (s *Service) SaveWorkout(ctx context.Context, me domain.User, workoutID, name string) (domain.Routine, error) {
	w, err := s.workouts.GetWorkout(ctx, me, workoutID)
	if err != nil {
		return domain.Routine{}, err
	}
	return s.fromWorkout(ctx, me, w.Workout, name)
}

// fromWorkout turns w's exercises into a routine's, each set a target. Someone else's custom exercise isn't me's to
// use: it becomes me's of the same name, made the first time.
func (s *Service) fromWorkout(ctx context.Context, me domain.User, w domain.Workout, name string) (domain.Routine, error) {
	mine := map[string]domain.Exercise{} // me's custom exercises by lowercased name, read when first needed
	r := domain.Routine{Name: cmp.Or(strings.TrimSpace(name), w.Title)}
	for _, we := range w.Exercises {
		e := we.Exercise
		if e == nil {
			continue
		}
		if e.Custom && e.OwnerID != me.ID {
			copied, err := s.customLike(ctx, me, *e, mine)
			if err != nil {
				return domain.Routine{}, err
			}
			e = &copied
		}
		f := e.Kind.Fields()
		re := domain.RoutineExercise{ExerciseID: e.ID, Superset: we.Superset, Notes: we.Notes, Sets: []domain.RoutineSet{}}
		for _, set := range we.Sets {
			t := domain.RoutineSet{Type: set.Type}
			if f.Weight {
				t.WeightG = set.WeightG
			}
			if f.Reps {
				t.RepsMin, t.RepsMax = set.Reps, set.Reps
			}
			if f.Duration {
				t.DurationS = set.DurationS
			}
			if f.Distance {
				t.DistanceM = set.DistanceM
			}
			re.Sets = append(re.Sets, t)
		}
		r.Exercises = append(r.Exercises, re)
	}
	return s.CreateRoutine(ctx, me, r)
}

// customLike is me's custom exercise named as e, made like e when me has none.
func (s *Service) customLike(ctx context.Context, me domain.User, e domain.Exercise, mine map[string]domain.Exercise) (domain.Exercise, error) {
	if len(mine) == 0 {
		all, err := s.exercises.ListExercises(ctx, me)
		if err != nil {
			return domain.Exercise{}, err
		}
		for _, o := range all {
			if o.Custom {
				mine[strings.ToLower(o.Name)] = o
			}
		}
	}
	if o, ok := mine[strings.ToLower(e.Name)]; ok {
		return o, nil
	}
	c, err := s.exercises.CreateExercise(ctx, me, exercises.ExerciseInput{Name: &e.Name, Kind: &e.Kind, Category: &e.Category,
		Equipment: &e.Equipment, PrimaryMuscles: &e.PrimaryMuscles, SecondaryMuscles: &e.SecondaryMuscles})
	if err != nil {
		return domain.Exercise{}, err
	}
	mine[strings.ToLower(c.Name)] = c
	return c, nil
}
