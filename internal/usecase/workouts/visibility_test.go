package workouts

import (
	"context"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/social"

	"github.com/kipit-labs/kipitfit/internal/domain"
	"github.com/kipit-labs/kipitfit/internal/ids"
)

// Friends see my friends-only and public workouts, anyone else only public
// ones, each read-only with me as its owner.
func TestOthersSeeVisibleWorkouts(t *testing.T) {
	ctx := context.Background()
	c := newEnv()
	lift := c.byKind[domain.KindWeightReps]
	start := time.Date(2026, 11, 20, 18, 0, 0, 0, time.UTC)
	put := func(v social.Visibility, i int, weight int) string {
		t.Helper()
		at := start.Add(time.Duration(i) * 24 * time.Hour)
		id := ids.New()
		_, err := c.PutWorkout(ctx, c.me, id, domain.Workout{Title: "W", Visibility: v, StartedAt: at, EndedAt: at.Add(time.Hour),
			Exercises: []domain.WorkoutExercise{{ExerciseID: lift.ID, Sets: []domain.WorkoutSet{{Type: domain.SetNormal, WeightG: ptr(weight), Reps: ptr(5)}}}}})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	follows, private, public := put("", 0, 100000), put(social.VisibilityPrivate, 1, 105000), put(social.VisibilityPublic, 2, 110000)
	if _, err := c.PutWorkout(ctx, c.me, ids.New(), domain.Workout{Title: "W", Visibility: "everyone"}); !domain.IsKind(err, domain.ErrVisibility) {
		t.Errorf("unknown visibility: %v", err)
	}

	seen := func(viewer domain.User) (out []string) {
		t.Helper()
		page, err := c.UserWorkouts(ctx, viewer, c.me.ID, "")
		if err != nil {
			t.Fatal(err)
		}
		for _, w := range page.Workouts {
			out = append(out, w.ID)
		}
		return out
	}
	if got := seen(c.me); len(got) != 3 {
		t.Errorf("mine: %v", got)
	}
	if got := seen(c.friend); len(got) != 2 || got[0] != public || got[1] != follows {
		t.Errorf("my friend sees %v", got)
	}
	if got := seen(c.stranger); len(got) != 1 || got[0] != public {
		t.Errorf("a stranger sees %v", got)
	}
	if _, err := c.UserWorkouts(ctx, c.me, "nobody", ""); !domain.IsKind(err, domain.ErrNotFound) {
		t.Errorf("unknown user: %v", err)
	}

	w, err := c.GetWorkout(ctx, c.friend, public)
	if err != nil {
		t.Fatal(err)
	}
	// Its records are mine, worked out from my history.
	if w.Owner == nil || w.Owner.ID != c.me.ID || w.Owner.Name != c.me.Name || len(w.Records) == 0 {
		t.Errorf("friend's view = %+v", w)
	}
	if w, _ := c.GetWorkout(ctx, c.me, public); w.Owner != nil {
		t.Errorf("my own workout has an owner: %+v", w.Owner)
	}
	for who, id := range map[string]string{"friend, private": private, "stranger, follows": follows} {
		viewer := c.friend
		if who == "stranger, follows" {
			viewer = c.stranger
		}
		if _, err := c.GetWorkout(ctx, viewer, id); !domain.IsKind(err, domain.ErrNotFound) {
			t.Errorf("%s: %v", who, err)
		}
	}
	if _, err := c.GetWorkout(ctx, c.stranger, public); err != nil {
		t.Errorf("stranger, public: %v", err)
	}
	// Seeing isn't editing.
	if err := c.DeleteWorkout(ctx, c.friend, public); !domain.IsKind(err, domain.ErrNotFound) {
		t.Errorf("friend deletes: %v", err)
	}
}

// The feed shows my friend's shared workouts, newest first, with their owner
// and the records they beat in the owner's history.
func TestFeed(t *testing.T) {
	ctx := context.Background()
	c := newEnv()
	lift := c.byKind[domain.KindWeightReps]
	start := time.Date(2026, 11, 20, 18, 0, 0, 0, time.UTC)
	put := func(u domain.User, v social.Visibility, i int) string {
		t.Helper()
		at := start.Add(time.Duration(i) * time.Hour)
		id := ids.New()
		_, err := c.PutWorkout(ctx, u, id, domain.Workout{Title: "W", Visibility: v, StartedAt: at, EndedAt: at.Add(time.Minute),
			Exercises: []domain.WorkoutExercise{{ExerciseID: lift.ID, Sets: []domain.WorkoutSet{{Type: domain.SetNormal, WeightG: ptr(50000 + i*1000), Reps: ptr(5)}}}}})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	put(c.friend, "", 0)
	put(c.friend, social.VisibilityPrivate, 1)
	put(c.me, social.VisibilityPublic, 2)
	put(c.stranger, social.VisibilityPublic, 3)
	shared := []string{}
	for i := range workoutsPage + 1 {
		shared = append(shared, put(c.friend, social.VisibilityPublic, 10+i))
	}
	page, err := c.Feed(ctx, c.me, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Workouts) != workoutsPage || page.Next == "" || page.Workouts[0].ID != shared[workoutsPage] {
		t.Fatalf("first page: %d workouts, next %q", len(page.Workouts), page.Next)
	}
	w := page.Workouts[0]
	if w.Owner == nil || w.Owner.ID != c.friend.ID || w.Owner.Name != c.friend.Name || len(w.Records) == 0 {
		t.Errorf("newest = %+v", w)
	}
	page, _ = c.Feed(ctx, c.me, page.Next)
	if len(page.Workouts) != 2 || page.Next != "" || page.Workouts[1].Records == nil {
		t.Fatalf("last page = %+v", page)
	}
	if page, _ := c.Feed(ctx, c.stranger, ""); len(page.Workouts) != 0 {
		t.Errorf("the stranger has no friends: %+v", page.Workouts)
	}
}
