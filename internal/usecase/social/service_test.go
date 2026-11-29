package social

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

func newService(users ...domain.User) *Service {
	us := fakeUsers{byID: map[string]domain.User{}}
	for _, u := range users {
		us.byID[u.ID] = u
	}
	return NewService(us, &fakeFriends{users: us, pairs: map[[2]string]domain.Friendship{}}, nil)
}

var (
	ana = domain.User{ID: "ana", Name: "Ana", Email: "ana@b.c", Visibility: domain.VisibilityFriends}
	bo  = domain.User{ID: "bo", Name: "Bo", Email: "bo@b.c", Visibility: domain.VisibilityFriends}
	cy  = domain.User{ID: "cy", Name: "Cy", Email: "cy@b.c", Visibility: domain.VisibilityPublic}
)

// A request becomes a friendship when the other side adds back; either side
// can end it.
func TestFriendRequests(t *testing.T) {
	ctx := context.Background()
	s := newService(ana, bo, cy)
	if _, err := s.AddFriend(ctx, ana, ana.ID); !errors.Is(err, ErrSelfFriend) {
		t.Fatalf("befriend yourself: %v", err)
	}
	if _, err := s.AddFriend(ctx, ana, "nobody"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("befriend nobody: %v", err)
	}
	if rel, err := s.AddFriend(ctx, ana, bo.ID); err != nil || rel != domain.RelationOutgoing {
		t.Fatalf("ana asks bo: %v, %v", rel, err)
	}
	if rel, _ := s.AddFriend(ctx, ana, bo.ID); rel != domain.RelationOutgoing {
		t.Fatalf("ana asks again: %v", rel)
	}
	if p, _ := s.Profile(ctx, bo, ana.ID); p.Relation != domain.RelationIncoming || p.User != ana.Person() {
		t.Fatalf("bo sees ana as %+v", p)
	}
	if rel, err := s.AddFriend(ctx, bo, ana.ID); err != nil || rel != domain.RelationFriends {
		t.Fatalf("bo accepts: %v, %v", rel, err)
	}
	if _, err := s.AddFriend(ctx, cy, ana.ID); err != nil {
		t.Fatal(err)
	}
	c, err := s.Connections(ctx, ana)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(c.Friends, []domain.Person{bo.Person()}) || !slices.Equal(c.Incoming, []domain.Person{cy.Person()}) || len(c.Outgoing) != 0 {
		t.Fatalf("ana's connections = %+v", c)
	}
	// Declining a request and unfriending are the same removal.
	if err := s.RemoveFriend(ctx, ana, cy.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.RemoveFriend(ctx, bo, ana.ID); err != nil {
		t.Fatal(err)
	}
	if p, _ := s.Profile(ctx, ana, bo.ID); p.Relation != domain.RelationNone {
		t.Fatalf("after unfriending: %+v", p)
	}
}

// What a viewer may see of an owner's workouts: all their own, friends' and
// public ones of a friend, public ones of anyone else.
func TestVisible(t *testing.T) {
	ctx := context.Background()
	s := newService(ana, bo, cy)
	levels := func(viewer string, owner domain.User) []domain.Visibility {
		t.Helper()
		u, vs, err := s.Visible(ctx, viewer, owner.ID)
		if err != nil || u.ID != owner.ID {
			t.Fatalf("visible: %+v, %v", u, err)
		}
		return vs
	}
	public := []domain.Visibility{domain.VisibilityPublic}
	if got := levels(ana.ID, ana); !slices.Equal(got, domain.Visibilities) {
		t.Errorf("own: %v", got)
	}
	if got := levels(bo.ID, ana); !slices.Equal(got, public) {
		t.Errorf("stranger: %v", got)
	}
	if got := levels("", ana); !slices.Equal(got, public) {
		t.Errorf("signed out: %v", got)
	}
	_, _ = s.AddFriend(ctx, ana, bo.ID)
	if got := levels(bo.ID, ana); !slices.Equal(got, public) {
		t.Errorf("pending request: %v", got)
	}
	_, _ = s.AddFriend(ctx, bo, ana.ID)
	if got := levels(bo.ID, ana); !slices.Equal(got, []domain.Visibility{domain.VisibilityFriends, domain.VisibilityPublic}) {
		t.Errorf("friend: %v", got)
	}
	if _, _, err := s.Visible(ctx, ana.ID, "nobody"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("unknown owner: %v", err)
	}

	// The profile says whether its workouts show by default.
	if p, _ := s.Profile(ctx, bo, ana.ID); !p.CanView || p.Visibility != domain.VisibilityFriends {
		t.Errorf("friend's profile: %+v", p)
	}
	if p, _ := s.Profile(ctx, cy, ana.ID); p.CanView {
		t.Errorf("stranger's view of a friends-only profile: %+v", p)
	}
	if p, _ := s.Profile(ctx, ana, cy.ID); !p.CanView {
		t.Errorf("public profile: %+v", p)
	}
	if _, err := s.Profile(ctx, ana, "nobody"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("unknown profile: %v", err)
	}
}
