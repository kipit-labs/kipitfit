package kipitid

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/client/clienttest"
	"github.com/kipit-labs/kipitid/social"

	"github.com/kipit-labs/kipitfit/internal/domain"
	"github.com/kipit-labs/kipitfit/internal/infrastructure/sqlite"
)

// blocking holds the next /changes call, once armed, until the next friendship import is done. It fails the next
// failImports imports.
type blocking struct {
	held, released sync.Once
	armed          bool
	entered        chan struct{}
	release        chan struct{}
	failImports    int
}

func (b *blocking) RoundTrip(r *http.Request) (*http.Response, error) {
	if b.failImports > 0 && strings.HasSuffix(r.URL.Path, "/import/friendships") {
		b.failImports--
		return nil, errors.New("kipitid is down")
	}
	if b.armed && strings.HasSuffix(r.URL.Path, "/changes") {
		b.held.Do(func() {
			close(b.entered)
			<-b.release
		})
	}
	res, err := http.DefaultTransport.RoundTrip(r)
	if b.armed && strings.HasSuffix(r.URL.Path, "/import/friendships") {
		b.released.Do(func() { close(b.release) })
	}
	return res, err
}

type world struct {
	k      *clienttest.Kipitid
	c      *client.Client
	st     *sqlite.Store
	puller *client.Puller
	hold   *blocking
}

func newWorld(t *testing.T) world {
	t.Helper()
	st, err := sqlite.Open(t.Context(), filepath.Join(t.TempDir(), "kipitfit.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	k := clienttest.NewKipitid(t, "fit", "secret")
	hold := &blocking{entered: make(chan struct{}), release: make(chan struct{})}
	c := client.New(client.Config{Issuer: k.URL, ClientID: "fit", ClientSecret: "secret", AppURL: "http://fit.test",
		HTTPClient: &http.Client{Transport: hold}}, nil)
	puller := c.Puller(st.People(k.URL), st)
	puller.Log = slog.New(slog.DiscardHandler)
	return world{k: k, c: c, st: st, puller: puller, hold: hold}
}

func (w world) user(t *testing.T, subject string) domain.User {
	t.Helper()
	id, err := w.st.People(w.k.URL).UserID(t.Context(), subject)
	if err != nil {
		t.Fatalf("%s: %v", subject, err)
	}
	u, err := w.st.GetUser(t.Context(), id)
	if err != nil {
		t.Fatalf("%s: %v", subject, err)
	}
	return u
}

// A sync in flight while a link takes the place of the person it made doesn't lose the person's friendships: the
// link moves them onto the account, in its transaction.
func TestLinkDuringSyncKeepsFriendships(t *testing.T) {
	ctx := t.Context()
	w := newWorld(t)
	for _, s := range []string{"sub-ana", "sub-bo"} {
		w.k.SetUser(client.User{Subject: s, Name: s})
	}
	if err := w.k.Befriend("sub-bo", "sub-ana", true); err != nil {
		t.Fatal(err)
	}
	if err := w.puller.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	bo := w.user(t, "sub-bo")
	ana, err := w.st.CreateUser(ctx, domain.User{Account: accounts.Account{Email: "ana@b.c", Name: "Ana", PasswordHash: "h"}})
	if err != nil {
		t.Fatal(err)
	}

	w.k.SetUser(client.User{Subject: "sub-cy", Name: "Cy"})
	w.hold.armed = true
	synced := make(chan error, 1)
	go func() { synced <- w.puller.Sync(context.WithoutCancel(ctx)) }()
	<-w.hold.entered
	if err := w.st.HandOver(ctx, accounts.ExternalIdentity{UserID: ana.ID, Issuer: w.k.URL, Subject: "sub-ana"}); err != nil {
		t.Fatal(err)
	}
	linked := make(chan error, 1)
	go func() { linked <- Kipitid{Puller: w.puller}.Linked(context.WithoutCancel(ctx), ana.ID) }()
	if err := <-synced; err != nil {
		t.Fatal(err)
	}
	if err := <-linked; err != nil {
		t.Fatal(err)
	}
	if err := w.puller.Sync(ctx); err != nil {
		t.Fatal(err)
	}

	f, err := w.st.GetFriendship(ctx, ana.ID, bo.ID)
	if err != nil || f.RequesterID != bo.ID || !f.Accepted {
		t.Errorf("ana and bo = %+v, %v", f, err)
	}
	if got := w.user(t, "sub-ana"); got.ID != ana.ID {
		t.Errorf("sub-ana is %+v, not the account", got)
	}
}

// A link kipitid didn't take holds: a friendship removed at kipitid meanwhile goes from the account by the sync, and
// finishing the link later doesn't bring it back.
func TestOwedLinkDoesNotBringBackRemovals(t *testing.T) {
	ctx := t.Context()
	w := newWorld(t)
	for _, s := range []string{"sub-ana", "sub-bo"} {
		w.k.SetUser(client.User{Subject: s, Name: s})
	}
	if err := w.k.Befriend("sub-bo", "sub-ana", true); err != nil {
		t.Fatal(err)
	}
	if err := w.puller.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	bo := w.user(t, "sub-bo")
	ana, _ := w.st.CreateUser(ctx, domain.User{Account: accounts.Account{Email: "ana@b.c", Name: "Ana", PasswordHash: "h"}})
	if err := w.st.HandOver(ctx, accounts.ExternalIdentity{UserID: ana.ID, Issuer: w.k.URL, Subject: "sub-ana"}); err != nil {
		t.Fatal(err)
	}
	k := Kipitid{Puller: w.puller}
	w.hold.failImports = 1
	if err := k.Linked(ctx, ana.ID); err == nil {
		t.Fatal("kipitid down took the link")
	}
	if err := w.c.RemoveFriend(ctx, "sub-bo", "sub-ana"); err != nil {
		t.Fatal(err)
	}
	if err := w.puller.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	if err := k.Linked(ctx, ana.ID); err != nil {
		t.Fatal(err)
	}
	if fs := w.k.Friendships(); len(fs) != 0 {
		t.Errorf("kipitid's = %+v", fs)
	}
	if f, err := w.st.GetFriendship(ctx, ana.ID, bo.ID); err == nil {
		t.Errorf("ana and bo = %+v", f)
	}
}

// Removing a friendship with an account kipitid doesn't know, or blocking them, happens here; between linked users, at
// kipitid.
func TestFriendsLocalWrites(t *testing.T) {
	ctx := t.Context()
	w := newWorld(t)
	for _, s := range []string{"sub-ana", "sub-bo"} {
		w.k.SetUser(client.User{Subject: s, Name: s})
	}
	if err := w.k.Befriend("sub-bo", "sub-ana", true); err != nil {
		t.Fatal(err)
	}
	if err := w.puller.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	ana, bo := w.user(t, "sub-ana"), w.user(t, "sub-bo")
	lo, _ := w.st.CreateUser(ctx, domain.User{Account: accounts.Account{Email: "lo@b.c", Name: "Lo", PasswordHash: "h"}})
	if err := w.st.CreateFriendship(ctx, social.Friendship{RequesterID: lo.ID, AddresseeID: ana.ID, CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	local := social.NewService(w.st, time.Now)
	f := Friends{Friends: w.puller.Friends(local), Local: local, People: w.st.People(w.k.URL)}
	if err := f.RemoveFriend(ctx, "", lo.ID); !errors.Is(err, social.ErrUnauthorized) {
		t.Errorf("signed out = %v", err)
	}
	if err := f.RemoveFriend(ctx, ana.ID, lo.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := w.st.GetFriendship(ctx, ana.ID, lo.ID); err == nil {
		t.Error("ana and lo are still friends")
	}
	if err := f.RemoveFriend(ctx, ana.ID, bo.ID); err != nil || len(w.k.Friendships()) != 0 {
		t.Errorf("ana and bo = %v, kipitid's %+v", err, w.k.Friendships())
	}

	// Blocks alike: kipitid never hears of lo, and holds ana's of bo.
	if err := f.Block(ctx, "", lo.ID); !errors.Is(err, social.ErrUnauthorized) {
		t.Errorf("signed out = %v", err)
	}
	for _, other := range []string{lo.ID, bo.ID} {
		if err := f.Block(ctx, ana.ID, other); err != nil {
			t.Fatal(err)
		}
		if blocked, err := local.Blocked(ctx, ana.ID, other); err != nil || !blocked {
			t.Errorf("ana blocked %s = %v, %v", other, blocked, err)
		}
	}
	if bs := w.k.Blocks(); len(bs) != 1 || bs[0].Blocker != "sub-ana" || bs[0].Blocked != "sub-bo" {
		t.Errorf("kipitid's blocks = %+v", bs)
	}
	for _, other := range []string{lo.ID, bo.ID} {
		if err := f.Unblock(ctx, ana.ID, other); err != nil {
			t.Fatal(err)
		}
		if blocked, err := local.Blocked(ctx, ana.ID, other); err != nil || blocked {
			t.Errorf("ana unblocked %s = %v, %v", other, blocked, err)
		}
	}
	if bs := w.k.Blocks(); len(bs) != 0 {
		t.Errorf("kipitid's blocks = %+v", bs)
	}
	if err := f.Block(ctx, ana.ID, "nobody"); !errors.Is(err, social.ErrNotFound) {
		t.Errorf("nobody = %v", err)
	}
}

// kipitid's change made just before a link, not pulled yet, arrives while the link is still owed: a visibility made
// wider there doesn't show the account's workouts to more people.
func TestLinkedPullsWhileOwed(t *testing.T) {
	ctx := t.Context()
	w := newWorld(t)
	w.k.SetUser(client.User{Subject: "sub-ana", Name: "Ana", Visibility: social.VisibilityFriends})
	if err := w.puller.Sync(ctx); err != nil {
		t.Fatal(err)
	}
	ana, _ := w.st.CreateUser(ctx, domain.User{Account: accounts.Account{Email: "ana@b.c", Name: "Ana", PasswordHash: "h"}, Visibility: social.VisibilityFriends})
	if err := w.st.HandOver(ctx, accounts.ExternalIdentity{UserID: ana.ID, Issuer: w.k.URL, Subject: "sub-ana"}); err != nil {
		t.Fatal(err)
	}
	w.k.SetUser(client.User{Subject: "sub-ana", Name: "Ana", Visibility: social.VisibilityPublic})
	if err := (Kipitid{Puller: w.puller}).Linked(ctx, ana.ID); err != nil {
		t.Fatal(err)
	}
	if err := w.st.SettleLink(ctx, ana.ID); err != nil {
		t.Fatal(err)
	}
	if got := w.user(t, "sub-ana"); got.Visibility != social.VisibilityFriends || got.KipitidVisibility != social.VisibilityPublic {
		t.Errorf("ana = %+v", got)
	}
}

// around runs before and after the sync's first write of a user.
type around struct {
	sqlite.People
	once          sync.Once
	before, after func()
}

func (a *around) UpsertUser(ctx context.Context, u client.User) (err error) {
	written := false
	a.once.Do(func() {
		a.before()
		err = a.People.UpsertUser(ctx, u)
		a.after()
		written = true
	})
	if written {
		return err
	}
	return a.People.UpsertUser(ctx, u)
}

// Someone signs in for the first time while a sync is bringing them, and changes their visibility at kipitid before it
// ends: the next sync, its poke's, brings the change.
func TestVisibilityChangedDuringSync(t *testing.T) {
	for _, v := range []social.Visibility{social.VisibilityPrivate, social.VisibilityFriends, social.VisibilityPublic} {
		ctx := t.Context()
		w := newWorld(t)
		if err := w.puller.Sync(ctx); err != nil {
			t.Fatal(err)
		}
		w.k.SetUser(client.User{Subject: "sub-ana", Name: "Ana", Visibility: social.VisibilityPublic})
		puller := w.c.Puller(&around{People: w.st.People(w.k.URL), before: func() {
			if _, err := w.st.CreateExternalUser(ctx, domain.User{Account: accounts.Account{Email: "ana@b.c", Name: "Ana"}},
				accounts.ExternalIdentity{Issuer: w.k.URL, Subject: "sub-ana"}); err != nil {
				t.Error(err)
			}
		}, after: func() {
			w.k.SetUser(client.User{Subject: "sub-ana", Name: "Ana", Visibility: v})
		}}, w.st)
		for range 2 {
			if err := puller.Sync(ctx); err != nil {
				t.Fatal(err)
			}
		}
		if got := w.user(t, "sub-ana"); got.Visibility != v || got.KipitidVisibility != v || got.VisibilityFrom != domain.FromKipitid {
			t.Errorf("%s: %+v", v, got)
		}
	}
}

func TestSynced(t *testing.T) {
	at := time.Now()
	if revoked, banned := (Kipitid{}).Synced(domain.User{SessionsRevokedAt: &at, KipitidBanned: true}); revoked != &at || !banned {
		t.Errorf("synced = %v, %v", revoked, banned)
	}
}
