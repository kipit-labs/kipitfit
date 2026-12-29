package workouts

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"unicode/utf8"

	"github.com/kipit-labs/kipitid/social"

	"github.com/kipit-labs/kipitfit/internal/domain"
	"github.com/kipit-labs/kipitfit/internal/usecase/exercises"
	"github.com/kipit-labs/kipitfit/internal/usecase/records"
)

const (
	workoutsPage = 20
	// A workout longer than this is a phone left running, not a session.
	maxWorkoutHours = 24
)

var (
	ErrWorkoutID    = domain.Coded(domain.ErrInvalid, "workout_id_invalid", "a workout id is a ULID made on the phone")
	ErrWorkoutTimes = domain.Coded(domain.ErrInvalid, "workout_times_invalid", "a workout ends after it starts, within a day")
	ErrWorkoutEmpty = domain.Coded(domain.ErrInvalid, "workout_empty", "log at least one set")
	ErrSetMissing   = domain.Coded(domain.ErrInvalid, "set_value_missing", "a set is missing a value its exercise needs")
	ErrRPE          = domain.Coded(domain.ErrInvalid, "rpe_invalid", "RPE goes from 6 to 10 in steps of 0.5")
)

// Service keeps each user's finished workouts and shows them to whoever
// their visibility lets see them.
type Service struct {
	repo         domain.WorkoutRepository
	routines     domain.RoutineRepository
	users        domain.UserRepository
	cards        domain.CardRenderer
	exercises    *exercises.Service
	records      *records.Service
	social       *social.Service
	interactions *social.Interactions
}

func NewService(repo domain.WorkoutRepository, routines domain.RoutineRepository, users domain.UserRepository,
	cards domain.CardRenderer, ex *exercises.Service, rec *records.Service, soc *social.Service, inter *social.Interactions,
) *Service {
	return &Service{repo: repo, routines: routines, users: users, cards: cards, exercises: ex, records: rec, social: soc,
		interactions: inter}
}

var ulidRE = regexp.MustCompile(`^[0-9A-HJKMNP-TV-Z]{26}$`)

// PutWorkout saves a finished workout under its phone-made id: created the
// first time, replaced after, so a finish sent twice saves once.
// The answer carries the records it beat.
func (s *Service) PutWorkout(ctx context.Context, me domain.User, id string, w domain.Workout) (records.WorkoutView, error) {
	saved, err := s.SaveWorkout(ctx, me, id, w)
	if err != nil {
		return records.WorkoutView{}, err
	}
	return s.workoutView(ctx, me, saved)
}

// SaveWorkout is PutWorkout without the records it beat, which cost a read
// of the whole history: what an import of many workouts calls.
func (s *Service) SaveWorkout(ctx context.Context, me domain.User, id string, w domain.Workout) (domain.Workout, error) {
	if !ulidRE.MatchString(id) {
		return domain.Workout{}, ErrWorkoutID
	}
	w.ID, w.UserID = id, me.ID
	var err error
	if w.Title, err = domain.Title(w.Title); err != nil {
		return domain.Workout{}, err
	}
	if utf8.RuneCountInString(w.Notes) > domain.MaxNotes {
		return domain.Workout{}, domain.ErrNotesTooLong
	}
	if w.Visibility != "" && !w.Visibility.Valid() {
		return domain.Workout{}, domain.ErrVisibility
	}
	w.Owner, w.Counts = nil, social.Counts{}
	if w.StartedAt.IsZero() || w.EndedAt.Before(w.StartedAt) || w.EndedAt.Sub(w.StartedAt).Hours() > maxWorkoutHours {
		return domain.Workout{}, ErrWorkoutTimes
	}
	w.StartedAt, w.EndedAt = w.StartedAt.UTC(), w.EndedAt.UTC()
	if w.RoutineID != "" {
		// The routine may have been deleted while the finish waited for signal: save anyway.
		if _, err := s.routines.GetRoutine(ctx, me.ID, w.RoutineID); domain.IsKind(err, domain.ErrNotFound) {
			w.RoutineID = ""
		} else if err != nil {
			return domain.Workout{}, err
		}
	}
	// The program may have changed while the finish waited: a day it can't have is left out, the workout saved anyway.
	if p := w.Program; p != nil && (p.Week < 0 || p.Week >= domain.MaxProgramWeeks || p.Day < 0 || p.Day >= domain.MaxProgramDays) {
		w.Program = nil
	}
	if len(w.Exercises) > domain.MaxExercises {
		return domain.Workout{}, domain.ErrTooManyExercises
	}
	w.VolumeG = 0
	sets := 0
	for i := range w.Exercises {
		we := &w.Exercises[i]
		e, err := s.exercises.GetExercise(ctx, me, we.ExerciseID)
		if err != nil {
			return domain.Workout{}, err
		}
		we.Exercise = nil
		if !domain.ValidSuperset(we.Superset) {
			return domain.Workout{}, domain.ErrSuperset
		}
		if utf8.RuneCountInString(we.Notes) > domain.MaxNotes {
			return domain.Workout{}, domain.ErrNotesTooLong
		}
		if len(we.Sets) > domain.MaxSets {
			return domain.Workout{}, domain.ErrTooManySets
		}
		for _, set := range we.Sets {
			if err := checkSet(e.Kind, set); err != nil {
				return domain.Workout{}, err
			}
			w.VolumeG += volume(e.Kind, set)
		}
		sets += len(we.Sets)
	}
	if sets == 0 {
		return domain.Workout{}, ErrWorkoutEmpty
	}
	return s.repo.PutWorkout(ctx, w)
}

// checkSet validates a logged set: the values its exercise takes, the ones it
// needs (the weight of a bodyweight exercise is optional), and the RPE.
func checkSet(k domain.Kind, s domain.WorkoutSet) error {
	if !slices.Contains(domain.SetTypes, s.Type) {
		return domain.ErrSetType
	}
	f := k.Fields()
	if !domain.InRange(s.WeightG, f.Weight, domain.MaxWeightG) || !domain.InRange(s.Reps, f.Reps, domain.MaxReps) ||
		!domain.InRange(s.DurationS, f.Duration, domain.MaxDurationS) || !domain.InRange(s.DistanceM, f.Distance, domain.MaxDistanceM) {
		return domain.ErrSetValue
	}
	if (k == domain.KindWeightReps && s.WeightG == nil) || (f.Reps && s.Reps == nil) ||
		(f.Duration && s.DurationS == nil) || (f.Distance && s.DistanceM == nil) {
		return ErrSetMissing
	}
	if s.RPE != nil && (*s.RPE < 60 || *s.RPE > 100 || *s.RPE%5 != 0) {
		return ErrRPE
	}
	return nil
}

// volume is the weight moved by a set that isn't a warm-up: the added weight
// for a weighted bodyweight exercise, nothing for an assisted one (P7 counts
// the bodyweight).
func volume(k domain.Kind, s domain.WorkoutSet) int {
	if s.Type == domain.SetWarmup || s.WeightG == nil || s.Reps == nil ||
		(k != domain.KindWeightReps && k != domain.KindWeightedBodyweight) {
		return 0
	}
	return *s.WeightG * *s.Reps
}

// Workouts is a page of history, newest first; Next is the cursor of the
// next page, "" on the last.
type Workouts struct {
	Workouts []records.WorkoutView `json:"workouts"`
	Next     string                `json:"next,omitempty"`
}

// ListWorkouts is a page of me's history.
func (s *Service) ListWorkouts(ctx context.Context, me domain.User, after string) (Workouts, error) {
	return s.UserWorkouts(ctx, me, me.ID, after)
}

// UserWorkouts is a page of a user's workouts that me may see.
func (s *Service) UserWorkouts(ctx context.Context, me domain.User, userID, after string) (Workouts, error) {
	owner, rel, err := s.owner(ctx, me.ID, userID)
	if err != nil {
		return Workouts{}, err
	}
	ws, err := s.repo.ListWorkouts(ctx, owner.ID, social.VisibleTo(rel), after, workoutsPage+1)
	if err != nil {
		return Workouts{}, err
	}
	ws, page := paged(ws)
	page.Workouts, err = s.views(ctx, me, owner, ws)
	return page, err
}

// Feed is a page of me's friends' workouts that they share, newest first.
func (s *Service) Feed(ctx context.Context, me domain.User, after string) (Workouts, error) {
	ws, err := s.repo.ListFeed(ctx, me.ID, after, workoutsPage+1)
	if err != nil {
		return Workouts{}, err
	}
	ws, page := paged(ws)
	page.Workouts = make([]records.WorkoutView, len(ws))
	// Each owner's records come from their own history.
	byOwner := map[string][]int{}
	for i, w := range ws {
		byOwner[w.UserID] = append(byOwner[w.UserID], i)
	}
	for ownerID, at := range byOwner {
		owner, err := s.users.GetUser(ctx, ownerID)
		if err != nil {
			return Workouts{}, err
		}
		theirs := make([]domain.Workout, len(at))
		for j, i := range at {
			theirs[j] = ws[i]
		}
		vs, err := s.views(ctx, me, owner, theirs)
		if err != nil {
			return Workouts{}, err
		}
		for j, i := range at {
			page.Workouts[i] = vs[j]
		}
	}
	return page, nil
}

// paged cuts a list fetched one past the page, setting the next page's cursor.
func paged(ws []domain.Workout) ([]domain.Workout, Workouts) {
	if len(ws) <= workoutsPage {
		return ws, Workouts{}
	}
	ws = ws[:workoutsPage]
	return ws, Workouts{Next: ws[workoutsPage-1].ID}
}

// GetWorkout returns a workout me owns, or one of someone else's that its
// visibility lets me see; any other is not found.
func (s *Service) GetWorkout(ctx context.Context, me domain.User, id string) (records.WorkoutView, error) {
	w, owner, err := s.visibleWorkout(ctx, me, id)
	if err != nil {
		return records.WorkoutView{}, err
	}
	vs, err := s.views(ctx, me, owner, []domain.Workout{w})
	if err != nil {
		return records.WorkoutView{}, err
	}
	return vs[0], nil
}

// owner returns a user and how viewer relates to them.
func (s *Service) owner(ctx context.Context, viewerID, ownerID string) (domain.User, social.Relation, error) {
	owner, err := s.users.GetUser(ctx, ownerID)
	if err != nil {
		return domain.User{}, "", err
	}
	rel, err := s.social.Relation(ctx, viewerID, ownerID)
	return owner, rel, err
}

// visibleWorkout returns a workout and its owner, when me may see it.
func (s *Service) visibleWorkout(ctx context.Context, me domain.User, id string) (domain.Workout, domain.User, error) {
	w, err := s.repo.FindWorkout(ctx, id)
	if err != nil {
		return domain.Workout{}, domain.User{}, err
	}
	owner, rel, err := s.owner(ctx, me.ID, w.UserID)
	if err != nil {
		return domain.Workout{}, domain.User{}, err
	}
	if !social.CanView(social.EffectiveVisibility(w.Visibility, owner.Visibility), rel) {
		return domain.Workout{}, domain.User{}, domain.ErrNotFound
	}
	return w, owner, nil
}

// Item is a workout as the kudos and comment rules see it.
func (s *Service) Item(ctx context.Context, id string) (social.Item, error) {
	w, err := s.repo.FindWorkout(ctx, id)
	return social.Item{ID: w.ID, OwnerID: w.UserID, Visibility: w.Visibility}, err
}

// views adds to owner's workouts the records they beat in owner's history,
// the kudos and comments on them, and the owner when it isn't me.
func (s *Service) views(ctx context.Context, me, owner domain.User, ws []domain.Workout) ([]records.WorkoutView, error) {
	ids := make([]string, len(ws))
	for i, w := range ws {
		ids[i] = w.ID
	}
	counts, err := s.interactions.Counts(ctx, me.ID, ids)
	if err != nil {
		return nil, err
	}
	p := owner.Person()
	for i := range ws {
		ws[i].Counts = counts[ws[i].ID]
		if owner.ID != me.ID {
			ws[i].Owner = &p
		}
	}
	return s.records.WithRecords(ctx, owner, ws, owner.ID == me.ID)
}

func (s *Service) workoutView(ctx context.Context, me domain.User, w domain.Workout) (records.WorkoutView, error) {
	vs, err := s.views(ctx, me, me, []domain.Workout{w})
	if err != nil {
		return records.WorkoutView{}, err
	}
	return vs[0], nil
}

func (s *Service) DeleteWorkout(ctx context.Context, me domain.User, id string) error {
	return s.repo.DeleteWorkout(ctx, me.ID, id)
}

// PreviousSets returns the sets of each exercise in me's latest workout with it, one list per time it appears there.
// shortcut: no cap on the answer; a workout's limits bound it to MaxExercises ids × MaxExercises times × MaxSets sets,
// all of me's own workouts; cap the times per exercise if that ever matters.
func (s *Service) PreviousSets(ctx context.Context, me domain.User, exerciseIDs []string) (map[string][][]domain.WorkoutSet, error) {
	if len(exerciseIDs) > domain.MaxExercises {
		return nil, fmt.Errorf("%w: at most %d exercises", domain.ErrInvalid, domain.MaxExercises)
	}
	// A routine with an exercise twice asks for it twice; each would add its times again.
	return s.repo.PreviousSets(ctx, me.ID, slices.Compact(slices.Sorted(slices.Values(exerciseIDs))))
}
