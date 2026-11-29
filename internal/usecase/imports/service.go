// Package imports brings the history of another workout app (Hevy, Strong)
// into kipitfit, matching its exercise names to the user's list.
package imports

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/kipit-labs/kipitid/social"

	"github.com/kipit-labs/kipitfit/internal/domain"
	"github.com/kipit-labs/kipitfit/internal/ids"
	"github.com/kipit-labs/kipitfit/internal/usecase/exercises"
	"github.com/kipit-labs/kipitfit/internal/usecase/workouts"
)

const maxWorkoutLength = 24 * time.Hour

var ErrImportEmpty = domain.Coded(domain.ErrInvalid, "import_empty", "the file has no workouts")

// Service imports workout exports.
type Service struct {
	parser    domain.WorkoutFileParser
	mappings  domain.ImportMappingRepository
	history   domain.WorkoutRepository
	exercises *exercises.Service
	workouts  *workouts.Service
}

func NewService(parser domain.WorkoutFileParser, mappings domain.ImportMappingRepository, history domain.WorkoutRepository,
	ex *exercises.Service, wk *workouts.Service,
) *Service {
	return &Service{parser: parser, mappings: mappings, history: history, exercises: ex, workouts: wk}
}

// File is an uploaded export: its bytes, the unit of weights it doesn't
// label, and the zone of its local times.
type File struct {
	Data []byte
	Unit domain.Unit
	Loc  *time.Location
}

// Match is what an exercise name of the file will be imported as: Exercise,
// or a new exercise of Kind when nil.
type Match struct {
	Name     string           `json:"name"`
	Sets     int              `json:"sets"`
	Exercise *domain.Exercise `json:"exercise"`
	Kind     domain.Kind      `json:"kind"`
}

// Preview is what an import of the file would bring: its workouts, how many
// are not in the history yet, and each exercise name's match.
type Preview struct {
	Source    domain.ImportSource `json:"source"`
	Workouts  int                 `json:"workouts"`
	New       int                 `json:"new"`
	Exercises []Match             `json:"exercises"`
}

// Result is what an import did.
type Result struct {
	Imported  int `json:"imported"`
	Skipped   int `json:"skipped"`
	Exercises int `json:"exercises"` // created
}

type plan struct {
	file    domain.WorkoutFile
	fresh   []domain.ImportedWorkout // not in the history yet
	matches []Match
}

func (s *Service) plan(ctx context.Context, me domain.User, f File) (plan, error) {
	if f.Unit != domain.UnitLb {
		f.Unit = domain.UnitKg
	}
	if f.Loc == nil {
		f.Loc = time.UTC
	}
	file, err := s.parser.ParseWorkouts(f.Data, f.Unit, f.Loc)
	if err != nil {
		return plan{}, err
	}
	if len(file.Workouts) == 0 {
		return plan{}, ErrImportEmpty
	}
	p := plan{file: file}
	// A workout starting the same minute as one already logged is that one.
	have, err := s.history.WorkoutsSince(ctx, me.ID, file.Workouts[0].StartedAt.Add(-time.Minute))
	if err != nil {
		return plan{}, err
	}
	started := map[int64]bool{} // Unix minutes: times read back may carry another *Location
	for _, w := range have {
		started[w.StartedAt.Unix()/60] = true
	}
	for _, w := range file.Workouts {
		if !started[w.StartedAt.Unix()/60] {
			p.fresh = append(p.fresh, w)
		}
	}
	list, err := s.exercises.ListExercises(ctx, me)
	if err != nil {
		return plan{}, err
	}
	saved, err := s.mappings.ImportMappings(ctx, me.ID)
	if err != nil {
		return plan{}, err
	}
	m := newMatcher(list, saved)
	at := map[string]int{}
	for _, w := range file.Workouts {
		for _, e := range w.Exercises {
			i, ok := at[e.Name]
			if !ok {
				i = len(p.matches)
				at[e.Name] = i
				p.matches = append(p.matches, Match{Name: e.Name})
			}
			p.matches[i].Sets += len(e.Sets)
		}
	}
	for i := range p.matches {
		mt := &p.matches[i]
		if e, ok := m.match(mt.Name); ok {
			mt.Exercise, mt.Kind = &e, e.Kind
			continue
		}
		var sets []domain.WorkoutSet
		for _, w := range file.Workouts {
			for _, e := range w.Exercises {
				if e.Name == mt.Name {
					sets = append(sets, e.Sets...)
				}
			}
		}
		mt.Kind = guessKind(sets)
	}
	return p, nil
}

// Preview reads the file and says what Import would do with it.
func (s *Service) Preview(ctx context.Context, me domain.User, f File) (Preview, error) {
	p, err := s.plan(ctx, me, f)
	if err != nil {
		return Preview{}, err
	}
	return Preview{Source: p.file.Source, Workouts: len(p.file.Workouts), New: len(p.fresh), Exercises: p.matches}, nil
}

// Import saves the file's workouts that aren't in the history yet. pick
// overrides the preview's matches: a name to an exercise id, or to "" for a
// new exercise. The choices are kept for the next import.
func (s *Service) Import(ctx context.Context, me domain.User, f File, pick map[string]string) (Result, error) {
	p, err := s.plan(ctx, me, f)
	if err != nil {
		return Result{}, err
	}
	var res Result
	target := map[string]domain.Exercise{}
	for _, mt := range p.matches {
		id, picked := pick[mt.Name]
		switch {
		case picked && id != "":
			e, err := s.exercises.GetExercise(ctx, me, id)
			if err != nil {
				return Result{}, err
			}
			target[mt.Name] = e
		case !picked && mt.Exercise != nil:
			target[mt.Name] = *mt.Exercise
		}
	}
	keep := map[string]string{}
	for _, mt := range p.matches {
		if _, ok := target[mt.Name]; ok {
			keep[mt.Name] = target[mt.Name].ID
			continue
		}
		e, created, err := s.create(ctx, me, mt)
		if err != nil {
			return Result{}, err
		}
		if created {
			res.Exercises++
		}
		target[mt.Name], keep[mt.Name] = e, e.ID
	}
	if err := s.mappings.SaveImportMappings(ctx, me.ID, keep); err != nil {
		return Result{}, err
	}
	res.Skipped = len(p.file.Workouts) - len(p.fresh)
	for _, iw := range p.fresh {
		w, ok := workout(iw, target)
		if !ok {
			res.Skipped++
			continue
		}
		if _, err := s.workouts.SaveWorkout(ctx, me, ids.New(), w); err != nil {
			return res, err
		}
		res.Imported++
	}
	return res, nil
}

// create makes the custom exercise a name stands for, or finds the one of
// that name made earlier.
func (s *Service) create(ctx context.Context, me domain.User, mt Match) (domain.Exercise, bool, error) {
	name := cut(strings.Join(strings.Fields(mt.Name), " "), 100)
	if name == "" {
		name = "?"
	}
	kind, equipment, muscles := mt.Kind, guessEquipment(name), []string{guessMuscle(name)}
	e, err := s.exercises.CreateExercise(ctx, me, exercises.ExerciseInput{
		Name: &name, Kind: &kind, Equipment: &equipment, PrimaryMuscles: &muscles,
	})
	if !errors.Is(err, exercises.ErrExerciseNameTaken) {
		return e, err == nil, err
	}
	list, err := s.exercises.ListExercises(ctx, me)
	if err != nil {
		return domain.Exercise{}, false, err
	}
	for _, e := range list {
		if e.Custom && strings.EqualFold(e.Name, name) {
			return e, false, nil
		}
	}
	return domain.Exercise{}, false, domain.ErrConflict
}

// workout is an exported workout as kipitfit keeps it: its sets fitted to
// the exercises they go to, within the app's limits; false when no set is
// left. Imports are private: years of history shouldn't flood the feed.
func workout(iw domain.ImportedWorkout, target map[string]domain.Exercise) (domain.Workout, bool) {
	title, err := domain.Title(cut(iw.Title, domain.MaxTitle))
	if err != nil {
		title = iw.StartedAt.Format("2006-01-02")
	}
	w := domain.Workout{Title: title, Notes: cut(iw.Notes, domain.MaxNotes), StartedAt: iw.StartedAt, EndedAt: iw.EndedAt,
		Visibility: social.VisibilityPrivate}
	if w.EndedAt.Before(w.StartedAt) || w.EndedAt.Sub(w.StartedAt) > maxWorkoutLength {
		w.EndedAt = w.StartedAt
	}
	for _, ie := range iw.Exercises {
		if len(w.Exercises) == domain.MaxExercises {
			break
		}
		e := target[ie.Name]
		we := domain.WorkoutExercise{ExerciseID: e.ID, Superset: ie.Superset, Notes: cut(ie.Notes, domain.MaxNotes)}
		for _, set := range ie.Sets {
			if fitted, ok := fitSet(e.Kind, set); ok && len(we.Sets) < domain.MaxSets {
				we.Sets = append(we.Sets, fitted)
			}
		}
		if len(we.Sets) > 0 {
			w.Exercises = append(w.Exercises, we)
		}
	}
	return w, len(w.Exercises) > 0
}

// fitSet keeps the values a kind takes, capped to the app's limits, a
// missing one it needs read as 0; false for a set with none of them.
func fitSet(k domain.Kind, s domain.WorkoutSet) (domain.WorkoutSet, bool) {
	f := k.Fields()
	out := domain.WorkoutSet{Type: s.Type, RPE: s.RPE}
	found := false
	for _, v := range []struct {
		in    *int
		out   **int
		takes bool
		max   int
	}{
		{s.WeightG, &out.WeightG, f.Weight, domain.MaxWeightG}, {s.Reps, &out.Reps, f.Reps, domain.MaxReps},
		{s.DurationS, &out.DurationS, f.Duration, domain.MaxDurationS}, {s.DistanceM, &out.DistanceM, f.Distance, domain.MaxDistanceM},
	} {
		if !v.takes {
			continue
		}
		n := 0
		if v.in != nil {
			n, found = min(*v.in, v.max), found || *v.in > 0
		}
		*v.out = &n
	}
	// A bodyweight exercise's weight is optional: none is none, not 0.
	if k != domain.KindWeightReps && f.Weight && s.WeightG == nil {
		out.WeightG = nil
	}
	return out, found
}

func cut(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return strings.TrimSpace(string([]rune(s)[:n]))
}
