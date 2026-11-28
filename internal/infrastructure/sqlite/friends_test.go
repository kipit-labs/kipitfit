package sqlite

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kipit-labs/kipitfit/internal/domain"
	"github.com/kipit-labs/kipitfit/internal/ids"
)

// A friendship is one row per pair, found from either side.
func TestFriendships(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana, _ := s.CreateUser(ctx, domain.User{Email: "ana@b.c", Name: "Ana", PasswordHash: "h"})
	bo, _ := s.CreateUser(ctx, domain.User{Email: "bo@b.c", Name: "Bo", PasswordHash: "h"})
	cy, _ := s.CreateUser(ctx, domain.User{Email: "cy@b.c", Name: "Cy", PasswordHash: "h"})

	if _, err := s.GetFriendship(ctx, ana.ID, bo.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("none yet: %v", err)
	}
	// Bo asks Ana, whichever id sorts first.
	if err := s.CreateFriendship(ctx, domain.Friendship{RequesterID: bo.ID, AddresseeID: ana.ID, CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateFriendship(ctx, domain.Friendship{RequesterID: ana.ID, AddresseeID: bo.ID, CreatedAt: time.Now()}); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("second request of the pair: %v", err)
	}
	f, err := s.GetFriendship(ctx, ana.ID, bo.ID)
	if err != nil || f.RequesterID != bo.ID || f.AddresseeID != ana.ID || f.Accepted {
		t.Fatalf("get = %+v, %v", f, err)
	}
	if err := s.CreateFriendship(ctx, domain.Friendship{RequesterID: ana.ID, AddresseeID: cy.ID, CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	if err := s.AcceptFriendship(ctx, bo.ID, ana.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.AcceptFriendship(ctx, bo.ID, cy.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("accept a request never sent: %v", err)
	}
	cs, err := s.ListConnections(ctx, ana.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(cs) != 2 || cs[0].User != bo.Person() || cs[0].Relation != domain.RelationFriends || cs[0].Since.IsZero() ||
		cs[1].User != cy.Person() || cs[1].Relation != domain.RelationOutgoing {
		t.Fatalf("ana's connections = %+v", cs)
	}
	if cs, _ := s.ListConnections(ctx, cy.ID); len(cs) != 1 || cs[0].Relation != domain.RelationIncoming {
		t.Fatalf("cy's connections = %+v", cs)
	}
	if err := s.DeleteFriendship(ctx, ana.ID, bo.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteFriendship(ctx, bo.ID, ana.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("delete twice: %v", err)
	}
}

// A workout's visibility is its own, else its owner's.
func TestWorkoutVisibility(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana, _ := s.CreateUser(ctx, domain.User{Email: "ana@b.c", PasswordHash: "h"})
	if ana.Visibility != domain.VisibilityFriends {
		t.Fatalf("default visibility %q", ana.Visibility)
	}
	if _, err := s.SyncLibrary(ctx, "v1", []domain.Exercise{libraryRow("bench", "Bench Press")}); err != nil {
		t.Fatal(err)
	}
	lib, _ := s.ListExercises(ctx, ana.ID)
	start := time.Date(2026, 11, 20, 18, 0, 0, 0, time.UTC)
	put := func(v domain.Visibility, i int) string {
		at := start.Add(time.Duration(i) * time.Hour)
		w, err := s.PutWorkout(ctx, domain.Workout{ID: ids.New(), UserID: ana.ID, Title: string(v), StartedAt: at, EndedAt: at, Visibility: v,
			Exercises: []domain.WorkoutExercise{{ExerciseID: lib[0].ID, Sets: []domain.WorkoutSet{{Type: domain.SetNormal, WeightG: ptr(1), Reps: ptr(1)}}}}})
		if err != nil {
			t.Fatal(err)
		}
		return w.ID
	}
	follows, private, public := put("", 0), put(domain.VisibilityPrivate, 1), put(domain.VisibilityPublic, 2)
	titles := func(visible ...domain.Visibility) (out []string) {
		ws, err := s.ListWorkouts(ctx, ana.ID, visible, "", 20)
		if err != nil {
			t.Fatal(err)
		}
		for _, w := range ws {
			out = append(out, w.ID)
		}
		return out
	}
	if got := titles(domain.VisibilityPublic); len(got) != 1 || got[0] != public {
		t.Errorf("public ones = %v", got)
	}
	if got := titles(domain.VisibilityFriends, domain.VisibilityPublic); len(got) != 2 || got[0] != public || got[1] != follows {
		t.Errorf("friends see %v", got)
	}
	ana.Visibility = domain.VisibilityPrivate
	if err := s.UpdateUser(ctx, ana); err != nil {
		t.Fatal(err)
	}
	if got := titles(domain.VisibilityFriends, domain.VisibilityPublic); len(got) != 1 {
		t.Errorf("friends see %v once ana is private", got)
	}
	if got := titles(domain.Visibilities...); len(got) != 3 {
		t.Errorf("ana sees %v", got)
	}
	w, err := s.FindWorkout(ctx, private)
	if err != nil || w.UserID != ana.ID || w.Visibility != domain.VisibilityPrivate || len(w.Exercises) != 1 {
		t.Fatalf("find = %+v, %v", w, err)
	}
	if w, _ := s.FindWorkout(ctx, follows); w.Visibility != "" {
		t.Errorf("following the profile read back as %q", w.Visibility)
	}
	if _, err := s.FindWorkout(ctx, "nope"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("find unknown: %v", err)
	}
}

// The feed is friends' workouts they share with friends or everyone, newest
// first, a page at a time; never the viewer's own, nor a stranger's.
func TestFeed(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	me, _ := s.CreateUser(ctx, domain.User{Email: "me@b.c", PasswordHash: "h"})
	ana, _ := s.CreateUser(ctx, domain.User{Email: "ana@b.c", PasswordHash: "h"})
	bo, _ := s.CreateUser(ctx, domain.User{Email: "bo@b.c", PasswordHash: "h"})
	cy, _ := s.CreateUser(ctx, domain.User{Email: "cy@b.c", PasswordHash: "h", Visibility: domain.VisibilityPublic})
	for _, u := range []domain.User{ana, bo} {
		if err := s.CreateFriendship(ctx, domain.Friendship{RequesterID: u.ID, AddresseeID: me.ID}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.AcceptFriendship(ctx, ana.ID, me.ID); err != nil { // bo's request stays pending
		t.Fatal(err)
	}
	if _, err := s.SyncLibrary(ctx, "v1", []domain.Exercise{libraryRow("bench", "Bench Press")}); err != nil {
		t.Fatal(err)
	}
	lib, _ := s.ListExercises(ctx, me.ID)
	start := time.Date(2026, 11, 20, 18, 0, 0, 0, time.UTC)
	n := 0
	put := func(u domain.User, v domain.Visibility) string {
		n++
		at := start.Add(time.Duration(n) * time.Hour)
		w, err := s.PutWorkout(ctx, domain.Workout{ID: ids.New(), UserID: u.ID, Title: "W", StartedAt: at, EndedAt: at, Visibility: v,
			Exercises: []domain.WorkoutExercise{{ExerciseID: lib[0].ID, Sets: []domain.WorkoutSet{{Type: domain.SetNormal, WeightG: ptr(1), Reps: ptr(1)}}}}})
		if err != nil {
			t.Fatal(err)
		}
		return w.ID
	}
	first := put(ana, "")
	put(ana, domain.VisibilityPrivate)
	put(me, domain.VisibilityPublic)
	put(bo, domain.VisibilityPublic)
	put(cy, "")
	last := put(ana, domain.VisibilityPublic)

	ws, err := s.ListFeed(ctx, me.ID, "", 1)
	if err != nil || len(ws) != 1 || ws[0].ID != last || len(ws[0].Exercises) != 1 {
		t.Fatalf("first page = %+v, %v", ws, err)
	}
	if ws, _ = s.ListFeed(ctx, me.ID, last, 20); len(ws) != 1 || ws[0].ID != first {
		t.Fatalf("next page = %+v", ws)
	}
	if ws, _ = s.ListFeed(ctx, cy.ID, "", 20); len(ws) != 0 {
		t.Fatalf("cy has no friends: %+v", ws)
	}
}
