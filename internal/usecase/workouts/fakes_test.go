package workouts

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"time"

	"github.com/kipit-labs/kipitid/accounts"

	"github.com/kipit-labs/kipitid/social"
	"github.com/kipit-labs/kipitid/social/socialtest"

	"github.com/kipit-labs/kipitfit/internal/domain"
	"github.com/kipit-labs/kipitfit/internal/usecase/exercises"
	"github.com/kipit-labs/kipitfit/internal/usecase/records"
)

func ptr[T any](v T) *T { return &v }

// fakeExercises is a fixed set of exercises.
type fakeExercises struct {
	domain.ExerciseRepository // only what follows is used
	byID                      map[string]domain.Exercise
	steps                     map[string]int
}

func (f fakeExercises) ExerciseSteps(context.Context, string) (map[string]int, error) {
	return f.steps, nil
}

func (f fakeExercises) GetExercise(_ context.Context, id string) (domain.Exercise, error) {
	e, ok := f.byID[id]
	if !ok {
		return domain.Exercise{}, domain.ErrNotFound
	}
	return e, nil
}

// fakeRoutines holds routines by id.
type fakeRoutines struct {
	domain.RoutineRepository // only what follows is used
	byID                     map[string]domain.Routine
}

func (f fakeRoutines) GetRoutine(_ context.Context, userID, id string) (domain.Routine, error) {
	r, ok := f.byID[id]
	if !ok || r.UserID != userID {
		return domain.Routine{}, domain.ErrNotFound
	}
	return r, nil
}

func (f fakeRoutines) ListRoutines(_ context.Context, userID string) ([]domain.Routine, error) {
	var out []domain.Routine
	for _, r := range f.byID {
		if r.UserID == userID {
			out = append(out, r)
		}
	}
	return out, nil
}

// fakeUsers holds accounts by id.
type fakeUsers struct {
	domain.UserRepository // only GetUser is used
	byID                  map[string]domain.User
}

func (f fakeUsers) GetUser(_ context.Context, id string) (domain.User, error) {
	u, ok := f.byID[id]
	if !ok {
		return domain.User{}, domain.ErrNotFound
	}
	return u, nil
}

// fakeCards "renders" a card as its title.
type fakeCards struct{}

func (fakeCards) RenderCard(c domain.WorkoutCard) ([]byte, error) {
	return []byte("png:" + c.Title), nil
}

// fakeWorkouts keeps workouts in memory like the SQLite store: scoped to
// their user, each exercise filled in on reading.
type fakeWorkouts struct {
	exercises fakeExercises
	users     fakeUsers
	social    *socialtest.Fake
	byID      map[string]domain.Workout
}

func (f *fakeWorkouts) read(w domain.Workout) domain.Workout {
	exs := make([]domain.WorkoutExercise, len(w.Exercises))
	for i, we := range w.Exercises {
		e := f.exercises.byID[we.ExerciseID]
		we.Exercise = &e
		exs[i] = we
	}
	w.Exercises = exs
	return w
}

func (f *fakeWorkouts) PutWorkout(_ context.Context, w domain.Workout) (domain.Workout, error) {
	if old, ok := f.byID[w.ID]; ok && old.UserID != w.UserID {
		return domain.Workout{}, domain.ErrNotFound
	}
	f.byID[w.ID] = w
	return f.read(w), nil
}

// mine is the user's workouts, oldest first.
func (f *fakeWorkouts) mine(userID string) []domain.Workout {
	out := []domain.Workout{}
	for _, w := range f.byID {
		if w.UserID == userID {
			out = append(out, f.read(w))
		}
	}
	slices.SortFunc(out, func(a, b domain.Workout) int {
		return cmp.Or(a.StartedAt.Compare(b.StartedAt), cmp.Compare(a.ID, b.ID))
	})
	return out
}

func (f *fakeWorkouts) ListWorkouts(_ context.Context, userID string, visible []social.Visibility, after string, limit int) ([]domain.Workout, error) {
	ws := slices.DeleteFunc(f.mine(userID), func(w domain.Workout) bool {
		return !slices.Contains(visible, cmp.Or(w.Visibility, f.users.byID[w.UserID].Visibility))
	})
	slices.Reverse(ws)
	if after != "" {
		i := slices.IndexFunc(ws, func(w domain.Workout) bool { return w.ID == after })
		ws = ws[i+1:]
	}
	return ws[:min(limit, len(ws))], nil
}

func (f *fakeWorkouts) WorkoutsSince(_ context.Context, userID string, from time.Time) ([]domain.Workout, error) {
	return slices.DeleteFunc(f.mine(userID), func(w domain.Workout) bool { return w.StartedAt.Before(from) }), nil
}

func (f *fakeWorkouts) ListFeed(_ context.Context, userID, after string, limit int) ([]domain.Workout, error) {
	ws := []domain.Workout{}
	for id := range f.users.byID {
		if fr, err := f.social.GetFriendship(context.Background(), userID, id); err == nil && fr.Accepted {
			ws = append(ws, f.mine(id)...)
		}
	}
	ws = slices.DeleteFunc(ws, func(w domain.Workout) bool {
		return cmp.Or(w.Visibility, f.users.byID[w.UserID].Visibility) == social.VisibilityPrivate
	})
	slices.SortFunc(ws, func(a, b domain.Workout) int {
		return cmp.Or(b.StartedAt.Compare(a.StartedAt), cmp.Compare(b.ID, a.ID))
	})
	if after != "" {
		i := slices.IndexFunc(ws, func(w domain.Workout) bool { return w.ID == after })
		ws = ws[i+1:]
	}
	return ws[:min(limit, len(ws))], nil
}

func (f *fakeWorkouts) FindWorkout(_ context.Context, id string) (domain.Workout, error) {
	w, ok := f.byID[id]
	if !ok {
		return domain.Workout{}, domain.ErrNotFound
	}
	return f.read(w), nil
}

func (f *fakeWorkouts) GetWorkout(_ context.Context, userID, id string) (domain.Workout, error) {
	w, ok := f.byID[id]
	if !ok || w.UserID != userID {
		return domain.Workout{}, domain.ErrNotFound
	}
	return f.read(w), nil
}

func (f *fakeWorkouts) DeleteWorkout(_ context.Context, userID, id string) error {
	if w, ok := f.byID[id]; !ok || w.UserID != userID {
		return domain.ErrNotFound
	}
	delete(f.byID, id)
	return nil
}

func (f *fakeWorkouts) PreviousSets(_ context.Context, userID string, exerciseIDs []string) (map[string][][]domain.WorkoutSet, error) {
	out := map[string][][]domain.WorkoutSet{}
	for _, w := range f.mine(userID) { // a later workout overwrites an earlier one
		times := map[string][][]domain.WorkoutSet{}
		for _, we := range w.Exercises {
			if slices.Contains(exerciseIDs, we.ExerciseID) {
				times[we.ExerciseID] = append(times[we.ExerciseID], we.Sets)
			}
		}
		maps.Copy(out, times)
	}
	return out, nil
}

func (f *fakeWorkouts) ExerciseSets(_ context.Context, userID string, exerciseIDs []string) ([]domain.LoggedSet, error) {
	out := []domain.LoggedSet{}
	for _, w := range f.mine(userID) {
		for i, we := range w.Exercises {
			if !slices.Contains(exerciseIDs, we.ExerciseID) {
				continue
			}
			for j, s := range we.Sets {
				out = append(out, domain.LoggedSet{WorkoutID: w.ID, RoutineID: w.RoutineID, Title: w.Title, StartedAt: w.StartedAt, ExerciseID: we.ExerciseID,
					Exercise: i, Set: j, Type: s.Type, WeightG: s.WeightG, Reps: s.Reps, RPE: s.RPE, DurationS: s.DurationS, DistanceM: s.DistanceM})
			}
		}
	}
	return out, nil
}

// env is the workouts of me, my friend and a stranger, with an exercise of
// each kind and a routine of mine.
// fakeMeasures holds weigh-ins, oldest first.
type fakeMeasures struct {
	domain.MeasurementRepository // only ListMeasurements is used
	rows                         []domain.Measurement
}

func (f *fakeMeasures) ListMeasurements(_ context.Context, userID string) ([]domain.Measurement, error) {
	var out []domain.Measurement
	for _, m := range f.rows {
		if m.UserID == userID {
			out = append(out, m)
		}
	}
	return out, nil
}

type env struct {
	*Service
	measures *fakeMeasures
	routines fakeRoutines
	store    fakeExercises
	records  *records.Service
	social   *social.Interactions
	users    fakeUsers
	me       domain.User
	friend   domain.User
	stranger domain.User
	byKind   map[domain.Kind]domain.Exercise
}

func newEnv() env {
	exs := fakeExercises{byID: map[string]domain.Exercise{}, steps: map[string]int{}}
	byKind := map[domain.Kind]domain.Exercise{}
	for _, k := range domain.Kinds {
		e := domain.Exercise{ID: "ex-" + string(k), Name: string(k), Kind: k, PrimaryMuscles: []string{"chest", "triceps"}}
		if k == domain.KindWeightReps {
			e.NameFr = "poids_reps" // a library exercise with a French name; the others have none
		}
		exs.byID[e.ID], byKind[k] = e, e
	}
	ex := exercises.NewService(exs)
	fake := socialtest.NewFake()
	users := fakeUsers{byID: map[string]domain.User{}}
	person := func(id, name string) domain.User {
		u := domain.User{Account: accounts.Account{ID: id, Name: name}, Visibility: social.VisibilityFriends}
		fake.AddPersonWithID(id, name, u.Visibility)
		users.byID[id] = u
		return u
	}
	me, friend, stranger := person("me", "Me"), person("friend", "Friend"), person("stranger", "Stranger")
	at := time.Date(2026, 11, 20, 8, 0, 0, 0, time.UTC)
	if fake.CreateFriendship(context.Background(), social.Friendship{RequesterID: me.ID, AddresseeID: friend.ID, CreatedAt: at}) != nil ||
		fake.AcceptFriendship(context.Background(), me.ID, friend.ID, at) != nil {
		panic("befriending in the fake failed")
	}
	repo := &fakeWorkouts{exercises: exs, users: users, social: fake, byID: map[string]domain.Workout{}}
	measures := &fakeMeasures{}
	rec := records.NewService(repo, measures, ex)
	soc := social.NewService(fake, time.Now)
	inter := social.NewInteractions(soc, fake)
	routines := fakeRoutines{byID: map[string]domain.Routine{"push": {ID: "push", UserID: me.ID, Name: "Push"}}}
	return env{Service: NewService(repo, routines, users, fakeCards{}, ex, rec, soc, inter), routines: routines, measures: measures, users: users, store: exs,
		records: rec, social: inter, me: me, friend: friend, stranger: stranger, byKind: byKind}
}
