package push

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/social"
	"github.com/kipit-labs/kipitid/social/socialtest"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

// fakeWorkouts holds one workout.
type fakeWorkouts struct {
	domain.WorkoutRepository // only FindWorkout is used
	w                        domain.Workout
}

func (f fakeWorkouts) FindWorkout(_ context.Context, id string) (domain.Workout, error) {
	if id != f.w.ID {
		return domain.Workout{}, domain.ErrNotFound
	}
	return f.w, nil
}

// What the social rules store through Friendships and Interactions reaches
// the other person's browser; a failed write, or no push service, sends nothing.
func TestSocialPushes(t *testing.T) {
	ctx := context.Background()
	e := newEnv()
	if err := e.Subscribe(ctx, e.bo, sub("https://web.push.apple.com/bo")); err != nil {
		t.Fatal(err)
	}
	if err := e.Subscribe(ctx, e.ana, sub("https://web.push.apple.com/ana")); err != nil {
		t.Fatal(err)
	}
	fake := socialtest.NewFake()
	fake.AddPersonWithID(e.ana.ID, e.ana.Name, social.VisibilityFriends)
	fake.AddPersonWithID(e.bo.ID, e.bo.Name, social.VisibilityFriends)
	soc := social.NewService(Friendships{Repo: fake, Push: e.Service}, time.Now)
	legs := domain.Workout{ID: "w1", UserID: e.bo.ID, Title: "Legs"}
	in := social.NewInteractions(soc, Interactions{InteractionRepo: fake, Push: e.Service, Workouts: fakeWorkouts{w: legs}})
	titles := func() []string {
		var out []string
		for _, s := range e.sender.sent {
			out = append(out, s.endpoint+" "+s.m.Title)
		}
		e.sender.sent = nil
		return out
	}

	_, _ = soc.AddFriend(ctx, e.ana.ID, e.bo.ID)
	_, _ = soc.AddFriend(ctx, e.ana.ID, e.bo.ID) // already asked: nothing stored, nothing sent
	_, _ = soc.AddFriend(ctx, e.bo.ID, e.ana.ID)
	if got := titles(); !slices.Equal(got, []string{"https://web.push.apple.com/bo Ana vous demande en ami",
		"https://web.push.apple.com/ana Bo accepted your friend request"}) {
		t.Fatalf("friend pushes = %v", got)
	}
	item := social.Item{ID: legs.ID, OwnerID: legs.UserID}
	if err := in.SetKudos(ctx, e.ana.ID, item, true); err != nil {
		t.Fatal(err)
	}
	if _, err := in.Comment(ctx, e.ana.ID, item, "Belle séance"); err != nil {
		t.Fatal(err)
	}
	if _, err := in.Comment(ctx, e.ana.ID, item, " "); err == nil {
		t.Fatal("blank comment stored")
	}
	if got := titles(); !slices.Equal(got, []string{"https://web.push.apple.com/bo Ana vous félicite",
		"https://web.push.apple.com/bo Ana a commenté Legs"}) {
		t.Fatalf("workout pushes = %v", got)
	}

	quiet := social.NewInteractions(soc, Interactions{InteractionRepo: fake, Workouts: fakeWorkouts{w: legs}})
	if _, err := quiet.Comment(ctx, e.ana.ID, item, "Encore"); err != nil {
		t.Fatal(err)
	}
	if got := titles(); len(got) != 0 {
		t.Errorf("sent with no push service: %v", got)
	}
}

// Connected to kipitid, its sync stores the friendships, made in any app: one made or accepted long ago (a snapshot
// replacing the copy) sends nothing.
func TestOldFriendshipsSendNothing(t *testing.T) {
	ctx := context.Background()
	e := newEnv()
	if err := e.Subscribe(ctx, e.bo, sub("https://web.push.apple.com/bo")); err != nil {
		t.Fatal(err)
	}
	if err := e.Subscribe(ctx, e.ana, sub("https://web.push.apple.com/ana")); err != nil {
		t.Fatal(err)
	}
	f := Friendships{Repo: socialtest.NewFake(), Push: e.Service}
	old := time.Now().Add(-time.Hour)
	if err := f.CreateFriendship(ctx, social.Friendship{RequesterID: e.ana.ID, AddresseeID: e.bo.ID, CreatedAt: old}); err != nil {
		t.Fatal(err)
	}
	if err := f.AcceptFriendship(ctx, e.ana.ID, e.bo.ID, old); err != nil {
		t.Fatal(err)
	}
	if len(e.sender.sent) != 0 {
		t.Errorf("sent %+v", e.sender.sent)
	}
}

// A friend request to someone who blocked its sender, made here or brought by the sync, tells them nothing.
func TestBlockedRequestSendsNothing(t *testing.T) {
	ctx := context.Background()
	e := newEnv()
	if err := e.Subscribe(ctx, e.bo, sub("https://web.push.apple.com/bo")); err != nil {
		t.Fatal(err)
	}
	fake := socialtest.NewFake()
	fake.AddPersonWithID(e.ana.ID, e.ana.Name, social.VisibilityFriends)
	fake.AddPersonWithID(e.bo.ID, e.bo.Name, social.VisibilityFriends)
	soc := social.NewService(Friendships{Repo: fake, Push: e.Service}, time.Now)
	if err := soc.Block(ctx, e.bo.ID, e.ana.ID); err != nil {
		t.Fatal(err)
	}
	if rel, err := soc.AddFriend(ctx, e.ana.ID, e.bo.ID); err != nil || rel != social.RelationOutgoing {
		t.Fatalf("ana asks = %q, %v", rel, err)
	}
	if len(e.sender.sent) != 0 {
		t.Errorf("sent %+v", e.sender.sent)
	}
}

// owed are the accounts owing kipitid their link.
type owed []string

func (o owed) OwedLinks(context.Context) ([]string, error) { return o, nil }

// The sync brings a linked account's friendships back from their import dated now: none is news while the link is
// owed, others' are.
func TestImportedFriendshipsSendNothing(t *testing.T) {
	ctx := context.Background()
	for name, c := range map[string]struct {
		owed owed
		want int
	}{
		"requester owes":  {owed{"ana"}, 0},
		"addressee owes":  {owed{"bo"}, 0},
		"someone else's":  {owed{"cy"}, 2},
		"no link is owed": {nil, 2},
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv()
			for i, id := range c.owed {
				c.owed[i] = map[string]string{"ana": e.ana.ID, "bo": e.bo.ID, "cy": "cy"}[id]
			}
			for _, u := range []domain.User{e.ana, e.bo} {
				if err := e.Subscribe(ctx, u, sub("https://web.push.apple.com/"+u.ID)); err != nil {
					t.Fatal(err)
				}
			}
			f := Friendships{Repo: socialtest.NewFake(), Push: e.Service, Links: c.owed}
			if err := f.CreateFriendship(ctx, social.Friendship{RequesterID: e.ana.ID, AddresseeID: e.bo.ID, CreatedAt: time.Now()}); err != nil {
				t.Fatal(err)
			}
			if err := f.AcceptFriendship(ctx, e.ana.ID, e.bo.ID, time.Now()); err != nil {
				t.Fatal(err)
			}
			if len(e.sender.sent) != c.want {
				t.Errorf("sent %+v", e.sender.sent)
			}
		})
	}
}
