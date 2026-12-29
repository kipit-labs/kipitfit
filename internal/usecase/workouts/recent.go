package workouts

import (
	"context"
	"slices"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

// recentSessions is how many workouts back the next weight is worked out from: two in a row of one routine, with a few
// of other routines between them.
const recentSessions = 6

// Recent is what the phone works an exercise's next weight out from (web/src/lib/suggest.ts).
type Recent struct {
	// StepG is me's own step for it, nil for the usual one of its equipment.
	StepG *int `json:"stepG"`
	// Sessions are the last workouts with it, newest first.
	Sessions []RecentSession `json:"sessions"`
}

// RecentSession is an exercise's sets in one workout, one list per time it appears there.
type RecentSession struct {
	RoutineID string                `json:"routineId,omitempty"`
	Times     [][]domain.WorkoutSet `json:"times"`
}

// Recent returns, by id, the exercises in me's routines and those me set a step for.
// shortcut: reads the whole history of these exercises to keep its end; cut it in SQL if it ever shows.
func (s *Service) Recent(ctx context.Context, me domain.User) (map[string]*Recent, error) {
	steps, err := s.exercises.Steps(ctx, me)
	if err != nil {
		return nil, err
	}
	rs, err := s.routines.ListRoutines(ctx, me.ID)
	if err != nil {
		return nil, err
	}
	out := map[string]*Recent{}
	for id, g := range steps {
		out[id] = &Recent{StepG: &g, Sessions: []RecentSession{}}
	}
	ids := []string{}
	for _, r := range rs {
		for _, e := range r.Exercises {
			if out[e.ExerciseID] == nil {
				out[e.ExerciseID] = &Recent{Sessions: []RecentSession{}}
			}
			ids = append(ids, e.ExerciseID)
		}
	}
	sets, err := s.repo.ExerciseSets(ctx, me.ID, slices.Compact(slices.Sorted(slices.Values(ids))))
	if err != nil {
		return nil, err
	}
	// The sets come oldest workout first and in order: a new workout starts a session, a new place in it a time.
	last := map[string]domain.LoggedSet{}
	for _, set := range sets {
		r, prev := out[set.ExerciseID], last[set.ExerciseID]
		if prev.WorkoutID != set.WorkoutID {
			r.Sessions = append(r.Sessions, RecentSession{RoutineID: set.RoutineID})
		}
		se := &r.Sessions[len(r.Sessions)-1]
		if prev.WorkoutID != set.WorkoutID || prev.Exercise != set.Exercise {
			se.Times = append(se.Times, nil)
		}
		n := len(se.Times) - 1
		se.Times[n] = append(se.Times[n], domain.WorkoutSet{Type: set.Type, WeightG: set.WeightG, Reps: set.Reps, RPE: set.RPE,
			DurationS: set.DurationS, DistanceM: set.DistanceM})
		last[set.ExerciseID] = set
	}
	for _, r := range out {
		r.Sessions = r.Sessions[max(0, len(r.Sessions)-recentSessions):]
		slices.Reverse(r.Sessions)
	}
	return out, nil
}
