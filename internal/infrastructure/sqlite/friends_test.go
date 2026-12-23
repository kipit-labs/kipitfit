package sqlite

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/kipit-labs/kipitid/client"

	"github.com/kipit-labs/kipitid/social"
	"github.com/kipit-labs/kipitid/social/socialtest"

	"github.com/kipit-labs/kipitfit/internal/domain"
	"github.com/kipit-labs/kipitfit/internal/ids"
)

// The store keeps friendships as the social rules expect.
func TestSocialRepo(t *testing.T) {
	socialtest.Run(t, func(t *testing.T) socialtest.Fixture {
		s := newStore(t)
		return socialtest.Fixture{Repo: s, NewPerson: personOf(t, s), NewNotJoined: func(name string, v social.Visibility) string {
			sub := ids.New()
			p := s.People(idp)
			err := p.UpsertUser(t.Context(), client.User{Subject: sub, Name: name, Visibility: v})
			id, errID := p.UserID(t.Context(), sub)
			if err = errors.Join(err, errID); err != nil {
				t.Fatal(err)
			}
			return id
		}}
	})
}

// personOf adds accounts to s: each call one with that name and visibility,
// returning its id.
func personOf(t *testing.T, s *Store) func(string, social.Visibility) string {
	return func(name string, v social.Visibility) string {
		u, err := s.CreateUser(context.Background(), domain.User{Account: accounts.Account{Email: ids.New() + "@b.c", Name: name, PasswordHash: "h"}, Visibility: v})
		if err != nil {
			t.Fatal(err)
		}
		return u.ID
	}
}

// workoutOf saves workouts to s: each call a one-set workout of the user's
// with that visibility, an hour after the last, returning its id.
func workoutOf(t *testing.T, s *Store) func(userID string, v social.Visibility) string {
	ctx := context.Background()
	if _, err := s.SyncLibrary(ctx, "v1", []domain.Exercise{libraryRow("bench", "Bench Press")}); err != nil {
		t.Fatal(err)
	}
	lib, _ := s.ListExercises(ctx, "")
	at := time.Date(2026, 11, 20, 18, 0, 0, 0, time.UTC)
	return func(userID string, v social.Visibility) string {
		at = at.Add(time.Hour)
		w, err := s.PutWorkout(ctx, domain.Workout{ID: ids.New(), UserID: userID, Title: "W", StartedAt: at, EndedAt: at, Visibility: v,
			Exercises: []domain.WorkoutExercise{{ExerciseID: lib[0].ID, Sets: []domain.WorkoutSet{{Type: domain.SetNormal, WeightG: ptr(1), Reps: ptr(1)}}}}})
		if err != nil {
			t.Fatal(err)
		}
		return w.ID
	}
}

// The queries that filter visibility in SQL agree with the social rule for
// every owner visibility, workout visibility and relation: a user's history
// as the viewer may see it, and the feed, which is friends' workouts only.
func TestVisibilityCases(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	person, put := personOf(t, s), workoutOf(t, s)
	soc := social.NewService(s, time.Now)
	shows := func(ws []domain.Workout, id string) bool {
		return slices.ContainsFunc(ws, func(w domain.Workout) bool { return w.ID == id })
	}
	for _, c := range socialtest.VisibilityCases {
		owner := person("Owner", c.Owner)
		viewer := owner
		if c.Relation != social.RelationSelf {
			viewer = person("Viewer", social.VisibilityFriends)
		}
		switch c.Relation {
		case social.RelationFriends, social.RelationOutgoing:
			if _, err := soc.AddFriend(ctx, viewer, owner); err != nil {
				t.Fatal(err)
			}
		case social.RelationIncoming:
			if _, err := soc.AddFriend(ctx, owner, viewer); err != nil {
				t.Fatal(err)
			}
		}
		if c.Relation == social.RelationFriends {
			if _, err := soc.AddFriend(ctx, owner, viewer); err != nil {
				t.Fatal(err)
			}
		}
		by := map[social.Relation][2]string{social.RelationBlocked: {viewer, owner}, social.RelationHidden: {owner, viewer}}
		if b, ok := by[c.Relation]; ok {
			if err := soc.Block(ctx, b[0], b[1]); err != nil {
				t.Fatal(err)
			}
		}
		if rel, err := soc.Relation(ctx, viewer, owner); err != nil || rel != c.Relation {
			t.Fatalf("%+v: relation set up as %q, %v", c, rel, err)
		}
		id := put(owner, c.Item)
		history, err := s.ListWorkouts(ctx, owner, social.VisibleTo(c.Relation), "", 20)
		if err != nil {
			t.Fatal(err)
		}
		if got := shows(history, id); got != c.Visible {
			t.Errorf("%+v: history shows it = %v", c, got)
		}
		feed, err := s.ListFeed(ctx, viewer, "", 20)
		if err != nil {
			t.Fatal(err)
		}
		if got := shows(feed, id); got != c.InFeed() {
			t.Errorf("%+v: feed shows it = %v", c, got)
		}
	}
}

// A workout's visibility is its own, else its owner's.
func TestWorkoutVisibility(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana, _ := s.CreateUser(ctx, domain.User{Account: accounts.Account{Email: "ana@b.c", PasswordHash: "h"}})
	if ana.Visibility != social.VisibilityFriends {
		t.Fatalf("default visibility %q", ana.Visibility)
	}
	if _, err := s.SyncLibrary(ctx, "v1", []domain.Exercise{libraryRow("bench", "Bench Press")}); err != nil {
		t.Fatal(err)
	}
	lib, _ := s.ListExercises(ctx, ana.ID)
	start := time.Date(2026, 11, 20, 18, 0, 0, 0, time.UTC)
	put := func(v social.Visibility, i int) string {
		at := start.Add(time.Duration(i) * time.Hour)
		w, err := s.PutWorkout(ctx, domain.Workout{ID: ids.New(), UserID: ana.ID, Title: string(v), StartedAt: at, EndedAt: at, Visibility: v,
			Exercises: []domain.WorkoutExercise{{ExerciseID: lib[0].ID, Sets: []domain.WorkoutSet{{Type: domain.SetNormal, WeightG: ptr(1), Reps: ptr(1)}}}}})
		if err != nil {
			t.Fatal(err)
		}
		return w.ID
	}
	follows, private, public := put("", 0), put(social.VisibilityPrivate, 1), put(social.VisibilityPublic, 2)
	titles := func(visible ...social.Visibility) (out []string) {
		ws, err := s.ListWorkouts(ctx, ana.ID, visible, "", 20)
		if err != nil {
			t.Fatal(err)
		}
		for _, w := range ws {
			out = append(out, w.ID)
		}
		return out
	}
	if got := titles(social.VisibilityPublic); len(got) != 1 || got[0] != public {
		t.Errorf("public ones = %v", got)
	}
	if got := titles(social.VisibilityFriends, social.VisibilityPublic); len(got) != 2 || got[0] != public || got[1] != follows {
		t.Errorf("friends see %v", got)
	}
	ana.Visibility = social.VisibilityPrivate
	if err := s.UpdateProfile(ctx, ana); err != nil {
		t.Fatal(err)
	}
	if got := titles(social.VisibilityFriends, social.VisibilityPublic); len(got) != 1 {
		t.Errorf("friends see %v once ana is private", got)
	}
	if got := titles(social.Visibilities...); len(got) != 3 {
		t.Errorf("ana sees %v", got)
	}
	w, err := s.FindWorkout(ctx, private)
	if err != nil || w.UserID != ana.ID || w.Visibility != social.VisibilityPrivate || len(w.Exercises) != 1 {
		t.Fatalf("find = %+v, %v", w, err)
	}
	if w, _ := s.FindWorkout(ctx, follows); w.Visibility != "" {
		t.Errorf("following the profile read back as %q", w.Visibility)
	}
	if _, err := s.FindWorkout(ctx, "nope"); !domain.IsKind(err, domain.ErrNotFound) {
		t.Errorf("find unknown: %v", err)
	}
}

// The feed is friends' workouts they share with friends or everyone, newest
// first, a page at a time; never the viewer's own, nor a stranger's.
func TestFeed(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	me, _ := s.CreateUser(ctx, domain.User{Account: accounts.Account{Email: "me@b.c", PasswordHash: "h"}})
	ana, _ := s.CreateUser(ctx, domain.User{Account: accounts.Account{Email: "ana@b.c", PasswordHash: "h"}})
	bo, _ := s.CreateUser(ctx, domain.User{Account: accounts.Account{Email: "bo@b.c", PasswordHash: "h"}})
	cy, _ := s.CreateUser(ctx, domain.User{Account: accounts.Account{Email: "cy@b.c", PasswordHash: "h"}, Visibility: social.VisibilityPublic})
	for _, u := range []domain.User{ana, bo} {
		if err := s.CreateFriendship(ctx, social.Friendship{RequesterID: u.ID, AddresseeID: me.ID, CreatedAt: time.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.AcceptFriendship(ctx, ana.ID, me.ID, time.Now()); err != nil { // bo's request stays pending
		t.Fatal(err)
	}
	if _, err := s.SyncLibrary(ctx, "v1", []domain.Exercise{libraryRow("bench", "Bench Press")}); err != nil {
		t.Fatal(err)
	}
	lib, _ := s.ListExercises(ctx, me.ID)
	start := time.Date(2026, 11, 20, 18, 0, 0, 0, time.UTC)
	n := 0
	put := func(u domain.User, v social.Visibility) string {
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
	put(ana, social.VisibilityPrivate)
	put(me, social.VisibilityPublic)
	put(bo, social.VisibilityPublic)
	put(cy, "")
	last := put(ana, social.VisibilityPublic)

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
