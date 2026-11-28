package workouts

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/kipit-labs/kipitfit/internal/domain"
	"github.com/kipit-labs/kipitfit/internal/ids"
)

// Whoever may see a workout may give it kudos and comment; a comment goes
// away by its author or the workout's owner; and the counts come with it.
func TestKudosAndComments(t *testing.T) {
	ctx := context.Background()
	c := newEnv()
	lift := c.byKind[domain.KindWeightReps]
	at := time.Date(2026, 11, 20, 18, 0, 0, 0, time.UTC)
	id := ids.New()
	if _, err := c.PutWorkout(ctx, c.me, id, domain.Workout{Title: "W", StartedAt: at, EndedAt: at.Add(time.Hour),
		Exercises: []domain.WorkoutExercise{{ExerciseID: lift.ID, Sets: []domain.WorkoutSet{{Type: domain.SetNormal, WeightG: ptr(50000), Reps: ptr(5)}}}}}); err != nil {
		t.Fatal(err)
	}

	// The stranger can't see it: nothing to like or comment.
	if err := c.SetKudos(ctx, c.stranger, id, true); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("stranger's kudos: %v", err)
	}
	if _, err := c.PostComment(ctx, c.stranger, id, "hi"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("stranger's comment: %v", err)
	}
	if _, err := c.Comments(ctx, c.stranger, id); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("stranger reads comments: %v", err)
	}

	for _, u := range []domain.User{c.friend, c.me} {
		if err := c.SetKudos(ctx, u, id, true); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := c.PostComment(ctx, c.friend, id, "  "); !errors.Is(err, ErrCommentEmpty) {
		t.Errorf("blank comment: %v", err)
	}
	if _, err := c.PostComment(ctx, c.friend, id, strings.Repeat("é", domain.MaxComment+1)); !errors.Is(err, ErrCommentTooLong) {
		t.Errorf("long comment: %v", err)
	}
	theirs, err := c.PostComment(ctx, c.friend, id, " Strong! ")
	if err != nil || theirs.Body != "Strong!" || theirs.Author != c.friend.Person() {
		t.Fatalf("comment = %+v, %v", theirs, err)
	}
	mine, _ := c.PostComment(ctx, c.me, id, "Thanks")

	w, _ := c.GetWorkout(ctx, c.friend, id)
	if w.Interactions != (domain.Interactions{Kudos: 2, Comments: 2, Kudoed: true}) {
		t.Errorf("friend's view: %+v", w.Interactions)
	}
	if err := c.SetKudos(ctx, c.friend, id, false); err != nil {
		t.Fatal(err)
	}
	if page, _ := c.Feed(ctx, c.friend, ""); page.Workouts[0].Interactions != (domain.Interactions{Kudos: 1, Comments: 2}) {
		t.Errorf("feed after taking kudos back: %+v", page.Workouts[0].Interactions)
	}

	// The friend can't delete my comment; I can delete theirs on my workout.
	if err := c.DeleteComment(ctx, c.friend, id, mine.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("friend deletes mine: %v", err)
	}
	if err := c.DeleteComment(ctx, c.me, id, theirs.ID); err != nil {
		t.Errorf("owner deletes theirs: %v", err)
	}
	if err := c.DeleteComment(ctx, c.me, "other", mine.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("comment on another workout: %v", err)
	}
	cs, err := c.Comments(ctx, c.friend, id)
	if err != nil || len(cs) != 1 || cs[0].ID != mine.ID {
		t.Errorf("comments left = %+v, %v", cs, err)
	}
}
