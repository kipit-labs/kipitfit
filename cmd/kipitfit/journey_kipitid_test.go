package main

// Connected to kipitid: its people, profiles and friendships come from its sync, friend actions go to it.
// clienttest's fake kipitid stands in for it; the client module's own journey runs against kipitid itself.

import (
	"context"
	"log/slog"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/accounts"
	kipitid "github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/client/clienttest"
	"github.com/kipit-labs/kipitid/social"

	"github.com/kipit-labs/kipitfit/internal/config"
	"github.com/kipit-labs/kipitfit/internal/domain"
	"github.com/kipit-labs/kipitfit/internal/ids"
	"github.com/kipit-labs/kipitfit/internal/infrastructure/sqlite"
)

type world struct {
	t   *testing.T
	k   *clienttest.Kipitid
	app *testApp
}

// connected serves the app signing in at a fake kipitid with an empty world.
func connected(t *testing.T) *world {
	t.Helper()
	k := clienttest.NewKipitid(t, "kipitfit", oidcSecret)
	return connectTo(t, k, newTestAppWith(t, nil, withOIDC(k.Provider, false)))
}

func connectTo(t *testing.T, k *clienttest.Kipitid, app *testApp) *world {
	t.Helper()
	if app.sync == nil {
		t.Fatal("not connected")
	}
	k.PokeURL = app.url + kipitid.PokePath
	return &world{t: t, k: k, app: app}
}

// person makes someone of kipitid's world.
func (w *world) person(subject, name string) {
	w.k.SetUser(kipitid.User{Subject: subject, Name: name, Unit: "kg", Visibility: social.VisibilityFriends})
}

// signIn makes someone of the world, who signs in to kipitfit in a new browser.
func (w *world) signIn(subject, name string) *client {
	w.t.Helper()
	w.person(subject, name)
	return w.signInAgain(subject)
}

// signInAgain signs subject in to kipitfit in a new browser.
func (w *world) signInAgain(subject string) *client {
	w.t.Helper()
	return w.signInFrom(&clienttest.User{Subject: subject})
}

// signInFrom signs u in to kipitfit in a new browser, from their kipitid session u.SID ("" for one kipitid never named).
func (w *world) signInFrom(u *clienttest.User) *client {
	w.t.Helper()
	subject := u.Subject
	u.Email, u.Name = subject+"@kipitfit.test", subject
	w.k.SignIn(u)
	b := w.app.browser(w.t)
	if at := b.visit(kipitid.StartPath); at.String() != appURL+"/" {
		w.t.Fatalf("%s signed in to %s", subject, at)
	}
	return b
}

// bySubject is the user kipitid's subject is here.
func (w *world) bySubject(subject string) (domain.User, error) {
	id, err := w.app.st.People(w.k.URL).UserID(context.Background(), subject)
	if err != nil {
		return domain.User{}, err
	}
	return w.app.st.GetUser(context.Background(), id)
}

// linkOwed links account id to subject at issuer, owing the link, as linking at a provider not kipitid yet did.
func linkOwed(st *sqlite.Store, id, issuer, subject string) error {
	_, err := st.LinkOwedIdentity(context.Background(), accounts.ExternalIdentity{UserID: id, Issuer: issuer, Subject: subject})
	return err
}

// pull is kipitid poking the app, and the app done pulling.
func (w *world) pull() {
	w.t.Helper()
	if err := w.k.Poke(); err != nil {
		w.t.Fatal(err)
	}
	if err := w.app.sync(context.Background()); err != nil {
		w.t.Fatal(err)
	}
}

func me(t *testing.T, c *client) user {
	t.Helper()
	var u user
	want(t, "me", c.do("GET", "/api/me", nil, &u), http.StatusOK)
	return u
}

type connections struct{ Friends, Incoming, Outgoing []social.Person }

func connectionsOf(t *testing.T, c *client) connections {
	t.Helper()
	var cs connections
	want(t, "connections", c.do("GET", "/api/social/connections", nil, &cs), http.StatusOK)
	return cs
}

func names(ps []social.Person) []string {
	out := make([]string, len(ps))
	for i, p := range ps {
		out[i] = p.Name
	}
	return out
}

// Everyone of the world is someone here, signed in or not yet; a friend request and its acceptance go to kipitid and
// show at once on both sides, and push once, wherever they were made.
func TestJourneyKipitidFriends(t *testing.T) {
	w := connected(t)
	ana, bo := w.signIn("sub-ana", "Ana"), w.signIn("sub-bo", "Bo")
	subscribe(t, ana, "https://web.push.apple.com/ana")
	subscribe(t, bo, "https://web.push.apple.com/bo")
	anaID, boID := me(t, ana).ID, me(t, bo).ID

	// Cy is on kipitid, not on kipitfit: she asks Ana from another app.
	w.person("sub-cy", "Cy")
	if err := w.k.Befriend("sub-cy", "sub-ana", false); err != nil {
		t.Fatal(err)
	}
	w.pull()
	cs := connectionsOf(t, ana)
	if !slices.Equal(names(cs.Incoming), []string{"Cy"}) {
		t.Fatalf("ana's = %+v", cs)
	}
	var notJoined []string
	want(t, "not on kipitfit", ana.do("GET", "/api/people/not-joined", nil, &notJoined), http.StatusOK)
	if !slices.Equal(notJoined, []string{cs.Incoming[0].ID}) {
		t.Errorf("not joined = %v, want Cy's id", notJoined)
	}
	if got := titles(w.app.sentPushes()); !slices.Equal(got, []string{"https://web.push.apple.com/ana Cy wants to be friends"}) {
		t.Errorf("pushed %v", got)
	}

	// Ana asks Bo here: kipitid has it, and Bo sees it at once.
	var rel struct{ Relation string }
	want(t, "ask bo", ana.do("PUT", "/api/social/friends/"+boID, nil, &rel), http.StatusOK)
	if rel.Relation != "outgoing" || !slices.Equal(names(connectionsOf(t, bo).Incoming), []string{"Ana"}) {
		t.Fatalf("asked: %+v, bo's %+v", rel, connectionsOf(t, bo))
	}
	want(t, "bo accepts", bo.do("PUT", "/api/social/friends/"+anaID, nil, &rel), http.StatusOK)
	if rel.Relation != "friends" || !slices.Equal(names(connectionsOf(t, ana).Friends), []string{"Bo"}) {
		t.Fatalf("accepted: %+v, ana's %+v", rel, connectionsOf(t, ana))
	}
	if !slices.ContainsFunc(w.k.Friendships(), func(f kipitid.Friendship) bool {
		return f.Requester == "sub-ana" && f.Addressee == "sub-bo" && f.Accepted
	}) {
		t.Errorf("kipitid's = %+v", w.k.Friendships())
	}
	w.pull() // the poke after each write brings nothing new: nothing pushes twice
	if got := titles(w.app.sentPushes()); !slices.Equal(got, []string{"https://web.push.apple.com/ana Bo accepted your friend request",
		"https://web.push.apple.com/bo Ana wants to be friends"}) {
		t.Errorf("pushed %v", got)
	}
	want(t, "befriend yourself", ana.do("PUT", "/api/social/friends/"+anaID, nil, nil), http.StatusBadRequest, "self_friend")

	// Ana declines Cy, unfriends Bo: gone on both sides at once.
	want(t, "decline cy", ana.do("DELETE", "/api/social/friends/"+cs.Incoming[0].ID, nil, nil), http.StatusNoContent)
	want(t, "unfriend bo", ana.do("DELETE", "/api/social/friends/"+boID, nil, nil), http.StatusNoContent)
	if got := connectionsOf(t, bo); len(got.Friends)+len(got.Incoming)+len(got.Outgoing) != 0 || len(w.k.Friendships()) != 0 {
		t.Errorf("bo's = %+v, kipitid's %+v", got, w.k.Friendships())
	}
}

// The profile kipitid holds is edited on its account page and comes only from the sync, as its changes from
// elsewhere do: kipitfit refuses it. The plates stay kipitfit's.
func TestJourneyKipitidProfile(t *testing.T) {
	w := connected(t)
	ana := w.signIn("sub-ana", "Ana")
	var st struct{ Account string }
	want(t, "state", ana.do("GET", "/api/auth/state", nil, &st), http.StatusOK)
	if st.Account != w.k.URL+"/account?from=kipitfit" {
		t.Errorf("account page = %q", st.Account)
	}
	for _, field := range []map[string]any{{"name": "Ana B"}, {"unit": "lb"}, {"language": "fr"}, {"visibility": "public"}} {
		want(t, "profile here", ana.do("PATCH", "/api/me", field, nil), http.StatusForbidden, "profile_at_provider")
	}
	want(t, "plates", ana.do("PATCH", "/api/me", map[string]any{"plates": map[string]any{"barG": 15000, "platesG": []int{5000}}}, nil),
		http.StatusOK)
	w.k.SetUser(kipitid.User{Subject: "sub-ana", Name: "Ana C", Language: "en", Unit: "lb", Visibility: social.VisibilityPublic})
	w.pull()
	var full struct {
		user
		Unit, Visibility string
		Plates           *struct{ BarG int }
	}
	want(t, "me", ana.do("GET", "/api/me", nil, &full), http.StatusOK)
	if full.Name != "Ana C" || full.Unit != "lb" || full.Visibility != "public" || full.Plates == nil || full.Plates.BarG != 15000 {
		t.Errorf("after kipitid's change: %+v", full)
	}
}

// A sign-out everywhere ends the sessions made before it, a ban all of them; deleting someone at kipitid deletes them
// here, even when the app only learns it from a snapshot.
func TestJourneyKipitidSignOutsAndDeletion(t *testing.T) {
	w := connected(t)
	ana, bo := w.signIn("sub-ana", "Ana"), w.signIn("sub-bo", "Bo")
	if err := w.k.Befriend("sub-ana", "sub-bo", true); err != nil {
		t.Fatal(err)
	}
	w.pull()

	w.k.SignOutEverywhere("sub-ana")
	w.pull()
	want(t, "ana, signed out everywhere", ana.do("GET", "/api/me", nil, nil), http.StatusUnauthorized, "signed_out")
	again := w.signInAgain("sub-ana")
	want(t, "ana, signed in since", again.do("GET", "/api/me", nil, nil), http.StatusOK)
	w.k.SetUser(kipitid.User{Subject: "sub-ana", Name: "Ana", Unit: "kg", Visibility: social.VisibilityFriends, Banned: true})
	w.pull()
	want(t, "ana, banned", again.do("GET", "/api/me", nil, nil), http.StatusUnauthorized, "signed_out")
	if u, err := w.bySubject("sub-ana"); err != nil || !u.KipitidBanned {
		t.Errorf("ana's ban = %+v, %v", u, err)
	}
	w.k.SetUser(kipitid.User{Subject: "sub-ana", Name: "Ana", Unit: "kg", Visibility: social.VisibilityFriends})
	w.pull()
	want(t, "ana, ban lifted", w.signInAgain("sub-ana").do("GET", "/api/me", nil, nil), http.StatusOK)

	// kipitid deletes Bo and is restored from a backup: the app takes a snapshot, which names Bo deleted.
	w.k.DeleteUser("sub-bo")
	w.k.NewEpoch()
	w.pull()
	want(t, "bo, deleted", bo.do("GET", "/api/me", nil, nil), http.StatusUnauthorized, "signed_out")
	if _, err := w.bySubject("sub-bo"); err == nil {
		t.Error("bo is still here")
	}
	if _, err := w.bySubject("sub-ana"); err != nil {
		t.Errorf("ana: %v", err)
	}
}

// Signing out of one kipitid session (one browser, or another app there) ends only the sessions signed in from it,
// and those from before kipitfit kept which: the others stay, and their kipitid session still signs in here.
func TestJourneyKipitidSignOutOneSession(t *testing.T) {
	w := connected(t)
	w.person("sub-ana", "Ana")
	before := time.Now().Add(-time.Hour)
	phone := w.signInFrom(&clienttest.User{Subject: "sub-ana", SID: "sid-phone", AuthTime: before})
	laptop := w.signInFrom(&clienttest.User{Subject: "sub-ana", SID: "sid-laptop", AuthTime: before})
	older := w.signInFrom(&clienttest.User{Subject: "sub-ana", AuthTime: before})

	w.k.SignOut("sub-ana", "sid-phone")
	w.pull()
	want(t, "the phone", phone.do("GET", "/api/me", nil, nil), http.StatusUnauthorized, "signed_out")
	want(t, "a session with no sid", older.do("GET", "/api/me", nil, nil), http.StatusUnauthorized, "signed_out")
	want(t, "the laptop", laptop.do("GET", "/api/me", nil, nil), http.StatusOK)
	again := w.signInFrom(&clienttest.User{Subject: "sub-ana", SID: "sid-laptop", AuthTime: before})
	want(t, "the laptop's kipitid session, signing in again", again.do("GET", "/api/me", nil, nil), http.StatusOK)
	// A later change of the profile carries the sign-out's time: still not a sign-out everywhere.
	u, _ := w.k.User("sub-ana")
	if u.SessionsRevokedAt == nil {
		t.Fatal("kipitid kept no sign-out")
	}
	u.Name = "Ana B"
	w.k.SetUser(u)
	w.pull()
	want(t, "the laptop, after a change", w.signInFrom(&clienttest.User{Subject: "sub-ana", SID: "sid-laptop", AuthTime: before}).
		do("GET", "/api/me", nil, nil), http.StatusOK)
}

// Connected, deleting the account leaves kipitfit: the person stays, with their friendships, not on kipitfit anymore.
func TestJourneyKipitidLeave(t *testing.T) {
	w := connected(t)
	ana, bo := w.signIn("sub-ana", "Ana"), w.signIn("sub-bo", "Bo")
	anaID := me(t, ana).ID
	if err := w.k.Befriend("sub-ana", "sub-bo", true); err != nil {
		t.Fatal(err)
	}
	w.pull()
	want(t, "leave", ana.do("DELETE", "/api/me", map[string]string{"password": ""}, nil), http.StatusNoContent)
	want(t, "ana, gone", ana.do("GET", "/api/me", nil, nil), http.StatusUnauthorized, "signed_out")
	var notJoined []string
	want(t, "not on kipitfit", bo.do("GET", "/api/people/not-joined", nil, &notJoined), http.StatusOK)
	if !slices.Equal(names(connectionsOf(t, bo).Friends), []string{"Ana"}) || !slices.Equal(notJoined, []string{anaID}) {
		t.Errorf("bo's = %+v, not joined %v", connectionsOf(t, bo), notJoined)
	}
	if _, ok := w.k.User("sub-ana"); !ok {
		t.Error("kipitid's account is gone")
	}
	// She comes back: the same person, on kipitfit again.
	if got := me(t, w.signInAgain("sub-ana")); got.ID != anaID {
		t.Errorf("back as %+v", got)
	}
}

// An app already linking people to the provider before it was kipitid pushes their friendships on its first sync;
// one linking later pushes theirs as they link, in the place of the person kipitid's sync had made for them. Their
// profile is kipitid's from then on, and the workouts that followed their visibility keep it.
func TestJourneyKipitidImport(t *testing.T) {
	alone := newTestApp(t, nil)
	admin := alone.setUp(t)
	ana := alone.join(t, admin, "ana@kipitfit.test", "Ana")
	bo := alone.join(t, admin, "bo@kipitfit.test", "Bo")
	cy := alone.join(t, admin, "cy@kipitfit.test", "Cy")
	anaID, boID, cyID := me(t, ana).ID, me(t, bo).ID, me(t, cy).ID
	want(t, "ana asks bo", ana.do("PUT", "/api/social/friends/"+boID, nil, nil), http.StatusOK)
	want(t, "bo accepts", bo.do("PUT", "/api/social/friends/"+anaID, nil, nil), http.StatusOK)
	want(t, "cy asks ana", cy.do("PUT", "/api/social/friends/"+anaID, nil, nil), http.StatusOK)
	subscribe(t, ana, "https://web.push.apple.com/ana")
	subscribe(t, cy, "https://web.push.apple.com/cy")
	for _, c := range []*client{ana, cy} {
		want(t, "private", c.do("PATCH", "/api/me", map[string]any{"visibility": "private"}, nil), http.StatusOK)
	}
	hers := ids.New()
	finish(t, ana, hers, "", libraryExercise(t, ana, "Barbell Squat").ID, time.Date(2026, 11, 20, 18, 0, 0, 0, time.UTC), set(100000, 5))

	// Ana and Bo linked to the provider before it was kipitid.
	k := clienttest.NewKipitid(t, "kipitfit", oidcSecret)
	ctx := context.Background()
	for id, subject := range map[string]string{anaID: "sub-ana", boID: "sub-bo"} {
		if err := linkOwed(alone.st, id, k.URL, subject); err != nil {
			t.Fatal(err)
		}
	}
	for s, name := range map[string]string{"sub-ana": "Ana K", "sub-bo": "Bo", "sub-cy": "Cy", "sub-di": "Di"} {
		k.SetUser(kipitid.User{Subject: s, Name: name, Unit: "kg", Visibility: social.VisibilityPublic})
	}
	w := connectTo(t, k, alone.restarted(t, withOIDC(k.Provider, false)))
	w.pull()
	// Linked before: kipitid's profile is Ana's now, public, but her private workout doesn't show to her friend Bo.
	if u, _ := w.app.st.GetUser(ctx, anaID); u.Name != "Ana K" || u.Visibility != social.VisibilityPublic || u.LinkOwed {
		t.Errorf("ana = %+v", u)
	}
	want(t, "ana's workout", w.signInAgain("sub-bo").do("GET", "/api/workouts/"+hers, nil, nil), http.StatusNotFound)
	if fs := k.Friendships(); len(fs) != 1 || fs[0].Requester != "sub-ana" || fs[0].Addressee != "sub-bo" || !fs[0].Accepted {
		t.Fatalf("imported = %+v", fs)
	}

	// Di, on kipitid only, asks Cy's person there, before Cy links.
	if err := k.Befriend("sub-di", "sub-cy", false); err != nil {
		t.Fatal(err)
	}
	w.pull()
	_ = w.app.sentPushes()
	k.SignIn(&clienttest.User{Subject: "sub-cy", Email: "cy@kipitfit.test", Name: "Cy"})
	b := w.app.browser(t)
	if at := b.visit(kipitid.StartPath); at.String() != appURL+"/link-account" {
		t.Fatalf("cy landed on %s", at)
	}
	var linked user
	want(t, "link", b.do("POST", kipitid.LinkPath, map[string]string{"password": password}, &linked), http.StatusOK)
	if linked.ID != cyID {
		t.Fatalf("linked as %+v", linked)
	}
	if u, _ := k.User("sub-cy"); u.Visibility != social.VisibilityPublic {
		t.Errorf("kipitid's cy = %+v", u)
	}
	if !slices.ContainsFunc(k.Friendships(), func(f kipitid.Friendship) bool { return f.Requester == "sub-cy" && f.Addressee == "sub-ana" }) {
		t.Errorf("cy's request didn't reach kipitid: %+v", k.Friendships())
	}
	cs := connectionsOf(t, b)
	if !slices.Equal(names(cs.Outgoing), []string{"Ana K"}) || !slices.Equal(names(cs.Incoming), []string{"Di"}) {
		t.Errorf("cy's = %+v", cs)
	}
	// The link moved Di's request onto Cy's account: no one was asked anything new.
	if got := titles(w.app.sentPushes()); len(got) != 0 {
		t.Errorf("the link pushed %v", got)
	}
}

// A sign-in waiting to link while kipitid bans the person, or signs them out everywhere, links nothing: the next
// sign-in links.
func TestJourneyKipitidHeldLink(t *testing.T) {
	alone := newTestApp(t, nil)
	admin := alone.setUp(t)
	cyID := me(t, alone.join(t, admin, "cy@kipitfit.test", "Cy")).ID
	k := clienttest.NewKipitid(t, "kipitfit", oidcSecret)
	k.SetUser(kipitid.User{Subject: "sub-cy", Name: "Cy", Unit: "kg", Visibility: social.VisibilityFriends})
	w := connectTo(t, k, alone.restarted(t, withOIDC(k.Provider, false)))
	w.pull()
	ctx := context.Background()

	// at is when Cy signed in at kipitid; zero for kipitid not saying.
	held := func(at time.Time) *client {
		k.SignIn(&clienttest.User{Subject: "sub-cy", Email: "cy@kipitfit.test", Name: "Cy", AuthTime: at})
		b := w.app.browser(t)
		if at := b.visit(kipitid.StartPath); at.String() != appURL+"/link-account" {
			t.Fatalf("cy landed on %s", at)
		}
		return b
	}
	b := held(time.Now().Add(-time.Minute))
	k.SignOutEverywhere("sub-cy")
	w.pull()
	want(t, "link, signed out everywhere", b.do("POST", kipitid.LinkPath, map[string]string{"password": password}, nil), http.StatusUnauthorized, "sign_in_revoked")
	b = held(time.Time{})
	k.SetUser(kipitid.User{Subject: "sub-cy", Name: "Cy", Unit: "kg", Visibility: social.VisibilityFriends, Banned: true})
	w.pull()
	want(t, "link, banned", b.do("POST", kipitid.LinkPath, map[string]string{"password": password}, nil), http.StatusForbidden, "banned")
	k.SetUser(kipitid.User{Subject: "sub-cy", Name: "Cy", Unit: "kg", Visibility: social.VisibilityFriends})
	w.pull()
	if u, _ := w.app.st.GetUser(ctx, cyID); u.PasswordHash == "" {
		t.Errorf("cy = %+v", u)
	}
	if ids, _ := w.app.st.ListIdentities(ctx, cyID); len(ids) != 0 {
		t.Errorf("cy linked anyway: %+v", ids)
	}

	k.SignIn(&clienttest.User{Subject: "sub-cy", Email: "cy@kipitfit.test", Name: "Cy"})
	b = w.app.browser(t)
	if at := b.visit(kipitid.StartPath); at.String() != appURL+"/link-account" {
		t.Fatalf("cy landed on %s", at)
	}
	var linked user
	want(t, "link", b.do("POST", kipitid.LinkPath, map[string]string{"password": password}, &linked), http.StatusOK)
	if linked.ID != cyID {
		t.Errorf("linked as %+v", linked)
	}
}

// A friendship from before kipitid with an account kipitid doesn't know (made here, never linked) is the app's alone:
// either side removes it here.
func TestJourneyKipitidRemoveLocalFriend(t *testing.T) {
	alone := newTestApp(t, nil)
	admin := alone.setUp(t)
	ana := alone.join(t, admin, "ana@kipitfit.test", "Ana")
	lo := alone.join(t, admin, "lo@kipitfit.test", "Lo")
	anaID, loID := me(t, ana).ID, me(t, lo).ID
	want(t, "lo asks ana", lo.do("PUT", "/api/social/friends/"+anaID, nil, nil), http.StatusOK)
	k := clienttest.NewKipitid(t, "kipitfit", oidcSecret)
	if err := linkOwed(alone.st, anaID, k.URL, "sub-ana"); err != nil {
		t.Fatal(err)
	}
	k.SetUser(kipitid.User{Subject: "sub-ana", Name: "Ana", Unit: "kg", Visibility: social.VisibilityFriends})
	w := connectTo(t, k, alone.restarted(t, withOIDC(k.Provider, false)))
	w.pull()
	b := w.signInAgain("sub-ana")
	if cs := connectionsOf(t, b); !slices.Equal(names(cs.Incoming), []string{"Lo"}) {
		t.Fatalf("ana's = %+v", cs)
	}
	want(t, "ana declines lo", b.do("DELETE", "/api/social/friends/"+loID, nil, nil), http.StatusNoContent)
	if cs := connectionsOf(t, b); len(cs.Incoming) != 0 {
		t.Errorf("ana's = %+v", cs)
	}
}

// A database holding kipitid's world doesn't run disconnected from kipitid: its friendships and people are kipitid's.
func TestKipitidDataNeedsKipitid(t *testing.T) {
	w := connected(t)
	w.signIn("sub-ana", "Ana")
	w.pull()
	plain := clienttest.New(t, "kipitfit", oidcSecret)
	for name, set := range map[string]func(*config.Config){
		"no provider":            func(*config.Config) {},
		"a provider not kipitid": withOIDC(plain, false),
	} {
		cfg := config.Config{SetupToken: setupToken, AppURL: "http://kipitfit.test"}
		set(&cfg)
		if _, err := wire(t.Context(), cfg, w.app.st, nil, &fakePush{gone: map[string]bool{}}, slog.New(slog.DiscardHandler)); err == nil {
			t.Errorf("%s: started", name)
		}
	}
}

// The first sync's import keeps who asked: Bo, whose subject sorts after Ana's, asked and Ana accepted.
func TestJourneyKipitidImportKeepsRequester(t *testing.T) {
	alone := newTestApp(t, nil)
	admin := alone.setUp(t)
	ana := alone.join(t, admin, "ana@kipitfit.test", "Ana")
	bo := alone.join(t, admin, "bo@kipitfit.test", "Bo")
	anaID, boID := me(t, ana).ID, me(t, bo).ID
	want(t, "bo asks ana", bo.do("PUT", "/api/social/friends/"+anaID, nil, nil), http.StatusOK)
	want(t, "ana accepts", ana.do("PUT", "/api/social/friends/"+boID, nil, nil), http.StatusOK)
	k := clienttest.NewKipitid(t, "kipitfit", oidcSecret)
	for id, subject := range map[string]string{anaID: "sub-ana", boID: "sub-bo"} {
		if err := linkOwed(alone.st, id, k.URL, subject); err != nil {
			t.Fatal(err)
		}
		k.SetUser(kipitid.User{Subject: subject, Name: subject, Unit: "kg", Visibility: social.VisibilityFriends})
	}
	w := connectTo(t, k, alone.restarted(t, withOIDC(k.Provider, false)))
	w.pull()
	if fs := k.Friendships(); len(fs) != 1 || fs[0].Requester != "sub-bo" || fs[0].Addressee != "sub-ana" || !fs[0].Accepted {
		t.Errorf("imported = %+v", fs)
	}
	if f, err := w.app.st.GetFriendship(context.Background(), anaID, boID); err != nil || f.RequesterID != boID || !f.Accepted {
		t.Errorf("here = %+v, %v", f, err)
	}
}
