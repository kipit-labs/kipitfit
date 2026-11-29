package workouts

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/kipit-labs/kipitfit/internal/domain"
	"github.com/kipit-labs/kipitfit/internal/usecase/exercises"
	"github.com/kipit-labs/kipitfit/internal/usecase/records"
	"github.com/kipit-labs/kipitfit/internal/usecase/social"
)

func ptr[T any](v T) *T { return &v }

// fakeExercises is a fixed set of exercises.
type fakeExercises struct {
	domain.ExerciseRepository // only GetExercise is used
	byID                      map[string]domain.Exercise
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
	domain.RoutineRepository // only GetRoutine is used
	byID                     map[string]domain.Routine
}

func (f fakeRoutines) GetRoutine(_ context.Context, userID, id string) (domain.Routine, error) {
	r, ok := f.byID[id]
	if !ok || r.UserID != userID {
		return domain.Routine{}, domain.ErrNotFound
	}
	return r, nil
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

// fakeFriends is a fixed set of accepted friendships.
type fakeFriends struct {
	domain.FriendshipRepository // only GetFriendship is used
	pairs                       map[[2]string]bool
}

func (f fakeFriends) GetFriendship(_ context.Context, a, b string) (domain.Friendship, error) {
	if !f.pairs[[2]string{a, b}] && !f.pairs[[2]string{b, a}] {
		return domain.Friendship{}, domain.ErrNotFound
	}
	return domain.Friendship{RequesterID: a, AddresseeID: b, Accepted: true}, nil
}

// fakeCards "renders" a card as its title.
type fakeCards struct{}

func (fakeCards) RenderCard(c domain.WorkoutCard) ([]byte, error) {
	return []byte("png:" + c.Title), nil
}

// fakeInteractions keeps kudos and comments in memory, comments in order.
type fakeInteractions struct {
	users    fakeUsers
	kudos    map[[2]string]bool // workout, user
	comments []domain.Comment
}

func (f *fakeInteractions) Interactions(_ context.Context, viewerID string, workoutIDs []string) (map[string]domain.Interactions, error) {
	out := map[string]domain.Interactions{}
	for k := range f.kudos {
		if slices.Contains(workoutIDs, k[0]) {
			i := out[k[0]]
			i.Kudos++
			i.Kudoed = i.Kudoed || k[1] == viewerID
			out[k[0]] = i
		}
	}
	for _, c := range f.comments {
		if slices.Contains(workoutIDs, c.WorkoutID) {
			i := out[c.WorkoutID]
			i.Comments++
			out[c.WorkoutID] = i
		}
	}
	return out, nil
}

func (f *fakeInteractions) AddKudos(_ context.Context, workoutID, userID string) error {
	f.kudos[[2]string{workoutID, userID}] = true
	return nil
}

func (f *fakeInteractions) RemoveKudos(_ context.Context, workoutID, userID string) error {
	delete(f.kudos, [2]string{workoutID, userID})
	return nil
}

func (f *fakeInteractions) ListComments(_ context.Context, workoutID string) ([]domain.Comment, error) {
	out := []domain.Comment{}
	for _, c := range f.comments {
		if c.WorkoutID == workoutID {
			out = append(out, c)
		}
	}
	return out, nil
}

func (f *fakeInteractions) CreateComment(_ context.Context, c domain.Comment) (domain.Comment, error) {
	c.ID, c.CreatedAt, c.Author = fmt.Sprint("c", len(f.comments)), time.Now(), f.users.byID[c.UserID].Person()
	f.comments = append(f.comments, c)
	return c, nil
}

func (f *fakeInteractions) GetComment(_ context.Context, workoutID, id string) (domain.Comment, error) {
	for _, c := range f.comments {
		if c.ID == id && c.WorkoutID == workoutID {
			return c, nil
		}
	}
	return domain.Comment{}, domain.ErrNotFound
}

func (f *fakeInteractions) DeleteComment(_ context.Context, id string) error {
	n := len(f.comments)
	f.comments = slices.DeleteFunc(f.comments, func(c domain.Comment) bool { return c.ID == id })
	if len(f.comments) == n {
		return domain.ErrNotFound
	}
	return nil
}

// fakeWorkouts keeps workouts in memory like the SQLite store: scoped to
// their user, each exercise filled in on reading.
type fakeWorkouts struct {
	exercises fakeExercises
	users     fakeUsers
	friends   fakeFriends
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

func (f *fakeWorkouts) ListWorkouts(_ context.Context, userID string, visible []domain.Visibility, after string, limit int) ([]domain.Workout, error) {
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
		if _, err := f.friends.GetFriendship(context.Background(), userID, id); err == nil && id != userID {
			ws = append(ws, f.mine(id)...)
		}
	}
	ws = slices.DeleteFunc(ws, func(w domain.Workout) bool {
		return cmp.Or(w.Visibility, f.users.byID[w.UserID].Visibility) == domain.VisibilityPrivate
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

func (f *fakeWorkouts) PreviousSets(_ context.Context, userID string, exerciseIDs []string) (map[string][]domain.WorkoutSet, error) {
	out := map[string][]domain.WorkoutSet{}
	for _, w := range f.mine(userID) { // a later workout overwrites an earlier one
		for _, we := range w.Exercises {
			if slices.Contains(exerciseIDs, we.ExerciseID) {
				out[we.ExerciseID] = we.Sets
			}
		}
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
				out = append(out, domain.LoggedSet{WorkoutID: w.ID, Title: w.Title, StartedAt: w.StartedAt, ExerciseID: we.ExerciseID,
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
	users    fakeUsers
	me       domain.User
	friend   domain.User
	stranger domain.User
	byKind   map[domain.Kind]domain.Exercise
}

func newEnv() env {
	exs := fakeExercises{byID: map[string]domain.Exercise{}}
	byKind := map[domain.Kind]domain.Exercise{}
	for _, k := range domain.Kinds {
		e := domain.Exercise{ID: "ex-" + string(k), Name: string(k), Kind: k, PrimaryMuscles: []string{"chest", "triceps"}}
		if k == domain.KindWeightReps {
			e.NameFr = "poids_reps" // a library exercise with a French name; the others have none
		}
		exs.byID[e.ID], byKind[k] = e, e
	}
	ex := exercises.NewService(exs)
	me := domain.User{ID: "me", Name: "Me", Visibility: domain.VisibilityFriends}
	friend := domain.User{ID: "friend", Name: "Friend", Visibility: domain.VisibilityFriends}
	stranger := domain.User{ID: "stranger", Name: "Stranger", Visibility: domain.VisibilityFriends}
	users := fakeUsers{byID: map[string]domain.User{me.ID: me, friend.ID: friend, stranger.ID: stranger}}
	friends := fakeFriends{pairs: map[[2]string]bool{{me.ID, friend.ID}: true}}
	repo := &fakeWorkouts{exercises: exs, users: users, friends: friends, byID: map[string]domain.Workout{}}
	measures := &fakeMeasures{}
	rec := records.NewService(repo, measures, ex)
	soc := social.NewService(users, friends, nil)
	routines := fakeRoutines{byID: map[string]domain.Routine{"push": {ID: "push", UserID: me.ID, Name: "Push"}}}
	inter := &fakeInteractions{users: users, kudos: map[[2]string]bool{}}
	return env{Service: NewService(repo, routines, inter, fakeCards{}, ex, rec, soc, nil), routines: routines, measures: measures, users: users, store: exs, records: rec, me: me,
		friend: friend, stranger: stranger, byKind: byKind}
}
