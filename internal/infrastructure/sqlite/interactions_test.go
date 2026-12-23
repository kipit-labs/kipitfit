package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/social"
	"github.com/kipit-labs/kipitid/social/socialtest"
)

// The store keeps kudos and comments on workouts as the social rules expect.
func TestInteractionRepo(t *testing.T) {
	socialtest.RunInteractions(t, func(t *testing.T) socialtest.InteractionFixture {
		s := newStore(t)
		put := workoutOf(t, s)
		return socialtest.InteractionFixture{Repo: s, NewPerson: personOf(t, s),
			NewItem: func(ownerID string) string { return put(ownerID, "") },
			Block: func(blocker, blocked string) error {
				return s.CreateBlock(context.Background(), social.Block{BlockerID: blocker, BlockedID: blocked, CreatedAt: time.Now()})
			}}
	})
}

// Deleting a workout takes its kudos and comments.
func TestDeleteWorkoutTakesInteractions(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana := personOf(t, s)("Ana", social.VisibilityFriends)
	w := workoutOf(t, s)(ana, "")
	if err := s.AddKudos(ctx, w, ana, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateComment(ctx, social.Comment{ItemID: w, Author: social.Person{ID: ana}, Body: "PB", CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteWorkout(ctx, ana, w); err != nil {
		t.Fatal(err)
	}
	if c, _ := s.InteractionCounts(ctx, ana, []string{w}); len(c) != 0 {
		t.Fatalf("kudos and comments of a deleted workout: %+v", c)
	}
}
