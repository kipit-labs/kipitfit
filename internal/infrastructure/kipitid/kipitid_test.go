package kipitid

import (
	"context"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/client/clienttest"

	"github.com/kipit-labs/kipitfit/internal/domain"
	"github.com/kipit-labs/kipitfit/internal/infrastructure/sqlite"
)

// blocking holds the next /changes call, once armed, until the next friendship import is done.
type blocking struct {
	held, released sync.Once
	armed          bool
	entered        chan struct{}
	release        chan struct{}
}

func (b *blocking) RoundTrip(r *http.Request) (*http.Response, error) {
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
	return world{k: k, st: st, puller: puller, hold: hold}
}

func (w world) user(t *testing.T, subject string) domain.User {
	t.Helper()
	u, err := w.st.GetUserBySubject(t.Context(), w.k.URL, subject)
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
	ana, err := w.st.CreateUser(ctx, domain.User{Email: "ana@b.c", Name: "Ana", PasswordHash: "h"})
	if err != nil {
		t.Fatal(err)
	}

	w.k.SetUser(client.User{Subject: "sub-cy", Name: "Cy"})
	w.hold.armed = true
	synced := make(chan error, 1)
	go func() { synced <- w.puller.Sync(context.WithoutCancel(ctx)) }()
	<-w.hold.entered
	if err := w.st.LinkSubject(ctx, ana.ID, w.k.URL, "sub-ana"); err != nil {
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
