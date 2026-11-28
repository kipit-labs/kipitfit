package sqlite

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kipit-labs/kipitfit/internal/domain"
	"github.com/kipit-labs/kipitfit/internal/ids"
)

func TestKudosAndComments(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana, _ := s.CreateUser(ctx, domain.User{Email: "ana@b.c", Name: "Ana", PasswordHash: "h"})
	bo, _ := s.CreateUser(ctx, domain.User{Email: "bo@b.c", Name: "Bo", PasswordHash: "h"})
	if _, err := s.SyncLibrary(ctx, "v1", []domain.Exercise{libraryRow("bench", "Bench Press")}); err != nil {
		t.Fatal(err)
	}
	lib, _ := s.ListExercises(ctx, ana.ID)
	at := time.Date(2026, 11, 20, 18, 0, 0, 0, time.UTC)
	w, err := s.PutWorkout(ctx, domain.Workout{ID: ids.New(), UserID: ana.ID, Title: "W", StartedAt: at, EndedAt: at,
		Exercises: []domain.WorkoutExercise{{ExerciseID: lib[0].ID, Sets: []domain.WorkoutSet{{Type: domain.SetNormal, WeightG: ptr(1), Reps: ptr(1)}}}}})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Interactions(ctx, bo.ID, []string{w.ID}); len(got) != 0 {
		t.Fatalf("none yet: %+v", got)
	}
	for range 2 { // a second kudos is a no-op
		if err := s.AddKudos(ctx, w.ID, bo.ID); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.AddKudos(ctx, w.ID, ana.ID); err != nil {
		t.Fatal(err)
	}
	c, err := s.CreateComment(ctx, domain.Comment{WorkoutID: w.ID, UserID: bo.ID, Body: "Strong!"})
	if err != nil || c.ID == "" || c.CreatedAt.IsZero() || c.Author != bo.Person() {
		t.Fatalf("create = %+v, %v", c, err)
	}
	if _, err := s.CreateComment(ctx, domain.Comment{WorkoutID: w.ID, UserID: ana.ID, Body: "Thanks"}); err != nil {
		t.Fatal(err)
	}
	got, err := s.Interactions(ctx, bo.ID, []string{w.ID, "other"})
	if err != nil || got[w.ID] != (domain.Interactions{Kudos: 2, Comments: 2, Kudoed: true}) || len(got) != 1 {
		t.Fatalf("bo's view = %+v, %v", got, err)
	}
	if err := s.RemoveKudos(ctx, w.ID, bo.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Interactions(ctx, bo.ID, []string{w.ID}); got[w.ID] != (domain.Interactions{Kudos: 1, Comments: 2}) {
		t.Fatalf("after taking kudos back = %+v", got)
	}

	cs, err := s.ListComments(ctx, w.ID)
	if err != nil || len(cs) != 2 || cs[0].Body != "Strong!" || cs[0].Author.Name != "Bo" || cs[1].Author.Name != "Ana" {
		t.Fatalf("comments = %+v, %v", cs, err)
	}
	if got, err := s.GetComment(ctx, w.ID, c.ID); err != nil || got.UserID != bo.ID {
		t.Fatalf("get = %+v, %v", got, err)
	}
	if _, err := s.GetComment(ctx, "other", c.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("get on another workout: %v", err)
	}
	if err := s.DeleteComment(ctx, c.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteComment(ctx, c.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("delete twice: %v", err)
	}
	// Deleting the workout takes its kudos and comments.
	if err := s.DeleteWorkout(ctx, ana.ID, w.ID); err != nil {
		t.Fatal(err)
	}
	if cs, _ := s.ListComments(ctx, w.ID); len(cs) != 0 {
		t.Fatalf("comments of a deleted workout: %+v", cs)
	}
}
