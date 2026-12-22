package workouts

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/social"

	"github.com/kipit-labs/kipitfit/internal/domain"
	"github.com/kipit-labs/kipitfit/internal/ids"
)

// Kudos and comments follow the workout's visibility, a comment goes away by
// its author or the workout's owner, and the counts come with the workout.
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
	item, err := c.Item(ctx, id)
	if err != nil || item.ID != id || item.OwnerID != c.me.ID || item.Visibility != "" {
		t.Fatalf("item = %+v, %v", item, err)
	}
	if _, err := c.Item(ctx, "other"); !domain.IsKind(err, domain.ErrNotFound) {
		t.Errorf("unknown item: %v", err)
	}

	// The stranger can't see it: nothing to like or comment.
	if err := c.social.SetKudos(ctx, c.stranger.ID, item, true); !domain.IsKind(err, domain.ErrNotFound) {
		t.Errorf("stranger's kudos: %v", err)
	}
	if _, err := c.social.Comment(ctx, c.stranger.ID, item, "hi"); !domain.IsKind(err, domain.ErrNotFound) {
		t.Errorf("stranger's comment: %v", err)
	}
	if _, err := c.social.Comments(ctx, c.stranger.ID, item); !domain.IsKind(err, domain.ErrNotFound) {
		t.Errorf("stranger reads comments: %v", err)
	}

	for _, u := range []domain.User{c.friend, c.me} {
		if err := c.social.SetKudos(ctx, u.ID, item, true); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := c.social.Comment(ctx, c.friend.ID, item, "  "); !errors.Is(err, social.ErrCommentEmpty) {
		t.Errorf("blank comment: %v", err)
	}
	if _, err := c.social.Comment(ctx, c.friend.ID, item, strings.Repeat("é", social.MaxComment+1)); !errors.Is(err, social.ErrCommentTooLong) {
		t.Errorf("long comment: %v", err)
	}
	theirs, err := c.social.Comment(ctx, c.friend.ID, item, " Strong! ")
	if err != nil || theirs.Body != "Strong!" || theirs.Author.ID != c.friend.ID || theirs.Author.Name != c.friend.Name {
		t.Fatalf("comment = %+v, %v", theirs, err)
	}
	mine, _ := c.social.Comment(ctx, c.me.ID, item, "Thanks")

	w, _ := c.GetWorkout(ctx, c.friend, id)
	if w.Counts != (social.Counts{Kudos: 2, Comments: 2, Kudoed: true}) {
		t.Errorf("friend's view: %+v", w.Counts)
	}
	if err := c.social.SetKudos(ctx, c.friend.ID, item, false); err != nil {
		t.Fatal(err)
	}
	if page, _ := c.Feed(ctx, c.friend, ""); page.Workouts[0].Counts != (social.Counts{Kudos: 1, Comments: 2}) {
		t.Errorf("feed after taking kudos back: %+v", page.Workouts[0].Counts)
	}

	// The friend can't delete my comment; I can delete theirs on my workout.
	if err := c.social.DeleteComment(ctx, c.friend.ID, item, mine.ID); !domain.IsKind(err, domain.ErrNotFound) {
		t.Errorf("friend deletes mine: %v", err)
	}
	if err := c.social.DeleteComment(ctx, c.me.ID, item, theirs.ID); err != nil {
		t.Errorf("owner deletes theirs: %v", err)
	}
	cs, err := c.social.Comments(ctx, c.friend.ID, item)
	if err != nil || len(cs) != 1 || cs[0].ID != mine.ID {
		t.Errorf("comments left = %+v, %v", cs, err)
	}
}
