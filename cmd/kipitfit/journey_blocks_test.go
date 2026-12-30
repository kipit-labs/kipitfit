package main

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/accounts"
	kipitid "github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/client/clienttest"
	"github.com/kipit-labs/kipitid/social"
	"github.com/kipit-labs/kipitid/social/socialtest"

	"github.com/kipit-labs/kipitfit/internal/domain"
	"github.com/kipit-labs/kipitfit/internal/ids"
)

// notOfOthers are the reads that show nothing of anyone else, or what a block doesn't change; the others are in
// blockedReads, so a new route goes to one of the two.
var notOfOthers = []string{
	"GET /api/auth/oidc/callback", "GET /api/auth/oidc/start", "GET /api/bests", "GET /api/exercises", "GET /api/exercises/{id}",
	"GET /api/exercises/{id}/progress", "GET /api/export.csv", "GET /api/export.json", "GET /api/folders", "GET /api/health",
	"GET /api/measurements", "GET /api/library", "GET /api/media/{key...}", "GET /api/previous", "GET /api/programs", "GET /api/push", "GET /api/recent", "GET /api/routines", "GET /api/stats",
	"GET /api/workouts",
	"GET /api/social/blocks",              // the people one blocked
	"GET /api/social/people/{id}/picture", // shown as the name is: one that disappears would tell the block
}

// blockable is an app whose people each share a workout, named after them, and cheer the admin's.
type blockable struct {
	t       *testing.T
	app     *testApp
	admin   *client
	people  map[string]*client
	workout map[string]string // by owner
	shared  string            // the admin's public workout
	squat   string
}

func newBlockable(t *testing.T) *blockable {
	app := newTestApp(t, nil)
	b := &blockable{t: t, app: app, admin: app.setUp(t), people: map[string]*client{}, workout: map[string]string{}}
	b.squat = libraryExercise(t, b.admin, "Barbell Squat").ID
	b.shared = b.train(b.admin, "Open legs", social.VisibilityPublic)
	return b
}

func (b *blockable) train(c *client, title string, v social.Visibility) string {
	b.t.Helper()
	id, at := ids.New(), time.Date(2026, 11, 20, 18, 0, 0, 0, time.UTC)
	want(b.t, "workout", c.do("PUT", "/api/workouts/"+id, map[string]any{"title": title, "visibility": v, "startedAt": at, "endedAt": at.Add(time.Hour),
		"exercises": []map[string]any{{"exerciseId": b.squat, "sets": []map[string]any{set(100000, 5)}}}}, nil), http.StatusOK)
	return id
}

func (b *blockable) person(name string, v social.Visibility) string {
	b.t.Helper()
	c := b.app.join(b.t, b.admin, strings.ToLower(ids.New())+"@kipitfit.test", name)
	id := me(b.t, c).ID
	want(b.t, "visibility", c.do("PATCH", "/api/me", map[string]any{"visibility": v}, nil), http.StatusOK)
	b.people[id], b.workout[id] = c, b.train(c, name+"'s legs", "")
	if v != social.VisibilityPrivate {
		want(b.t, "kudos", c.do("PUT", "/api/workouts/"+b.shared+"/kudos", nil, nil), http.StatusNoContent)
		want(b.t, "comment", c.do("POST", "/api/workouts/"+b.shared+"/comments", map[string]string{"body": "Strong"}, nil), http.StatusCreated)
	}
	return id
}

func (b *blockable) befriend(x, y string) {
	b.t.Helper()
	want(b.t, "ask", b.people[x].do("PUT", "/api/social/friends/"+y, nil, nil), http.StatusOK)
	want(b.t, "accept", b.people[y].do("PUT", "/api/social/friends/"+x, nil, nil), http.StatusOK)
}

func (b *blockable) block(blocker, blocked string) {
	b.t.Helper()
	want(b.t, "block", b.people[blocker].do("PUT", "/api/social/blocks/"+blocked, nil, nil), http.StatusNoContent)
}

// reads are kipitfit's reads of other people, by route. An AI agent reads its own person's data only (get_workout too:
// TestJourneyAgentReads), and a notification isn't asked for: TestJourneyBlock.
func (b *blockable) reads() []socialtest.BlockedRead {
	text := func(r response) string { return fmt.Sprintf("%d %s", r.status, r) }
	// did is for an answer that names no one: a success says other was found.
	did := func(r response, other string) string {
		if r.status < 300 {
			return other
		}
		return text(r)
	}
	get := func(path func(other string) string) func(string, string) string {
		return func(viewer, other string) string { return text(b.people[viewer].do("GET", path(other), nil, nil)) }
	}
	theirs := func(suffix string) func(string) string {
		return func(other string) string { return "/api/workouts/" + b.workout[other] + suffix }
	}
	fixed := func(path string) func(string) string { return func(string) string { return path } }
	return []socialtest.BlockedRead{
		{Name: "GET /api/feed", Read: get(fixed("/api/feed"))},
		{Name: "GET /api/social/connections", Read: get(fixed("/api/social/connections"))},
		{Name: "GET /api/social/people/{id}", Read: get(func(other string) string { return "/api/social/people/" + other }), Names: true},
		{Name: "GET /api/users/{id}/workouts", Read: get(func(other string) string { return "/api/users/" + other + "/workouts" })},
		{Name: "GET /api/workouts/{id}", Read: get(theirs(""))},
		{Name: "GET /workouts/{id}", Read: get(func(other string) string { return "/workouts/" + b.workout[other] })},
		{Name: "GET /api/workouts/{id}/card.png", Read: func(viewer, other string) string {
			return did(b.people[viewer].do("GET", theirs("/card.png")(other), nil, nil), other)
		}},
		{Name: "PUT /api/workouts/{id}/kudos", Read: func(viewer, other string) string {
			return did(b.people[viewer].do("PUT", theirs("/kudos")(other), nil, nil), other)
		}},
		{Name: "POST /api/workouts/{id}/comments", Read: func(viewer, other string) string {
			return did(b.people[viewer].do("POST", theirs("/comments")(other), map[string]string{"body": "Hi"}, nil), other)
		}},
		{Name: "POST /api/workouts/{id}/routine", Read: func(viewer, other string) string {
			return did(b.people[viewer].do("POST", theirs("/routine")(other), map[string]any{}, nil), other)
		}},
		// On someone else's workout.
		{Name: "GET /api/workouts/{id}/comments", Read: get(fixed("/api/workouts/" + b.shared + "/comments"))},
		{Name: "counts of kudos and comments", Read: func(viewer, other string) string {
			var w sharedWorkout
			b.people[viewer].do("GET", "/api/workouts/"+b.shared, nil, &w)
			if w.Kudos == 2 && w.Comments == 2 { // the viewer's own and other's
				return other
			}
			return fmt.Sprint(w.Kudos, w.Comments)
		}},
	}
}

// Someone blocked gets, of who blocked them, what they'd get of someone private; who blocked finds nothing of them.
func TestReadsRespectBlocks(t *testing.T) {
	var names []string
	for _, r := range (&blockable{}).reads() {
		names = append(names, r.Name)
	}
	for route, who := range ownRoutes {
		if method, _ := split(route); method == "GET" && who != admin && !slices.Contains(names, route) && !slices.Contains(notOfOthers, route) {
			t.Errorf("%s: does it show anything of others? List it in reads or notOfOthers", route)
		}
	}
	socialtest.RunBlocked(t, func(t *testing.T) socialtest.BlockedFixture {
		b := newBlockable(t)
		// The comments' ids and times change from one call to the next; the person's own is in both answers.
		return socialtest.BlockedFixture{NewPerson: b.person, Befriend: b.befriend, Block: b.block, Reads: b.reads()}
	})
}

// Ana blocks Bo: the friendship ends, he isn't told, and his new request reaches only him. Unblocking brings nothing back.
func TestJourneyBlock(t *testing.T) {
	b := newBlockable(t)
	anaID, boID := b.person("Ana", social.VisibilityPublic), b.person("Bo", social.VisibilityPublic)
	ana, bo := b.people[anaID], b.people[boID]
	b.befriend(anaID, boID)
	subscribe(t, ana, "https://web.push.apple.com/ana")
	subscribe(t, bo, "https://web.push.apple.com/bo")
	_ = b.app.sentPushes()

	want(t, "herself", ana.do("PUT", "/api/social/blocks/"+anaID, nil, nil), http.StatusBadRequest, "self_block")
	want(t, "nobody", ana.do("PUT", "/api/social/blocks/nobody", nil, nil), http.StatusNotFound)
	want(t, "not blocked", ana.do("DELETE", "/api/social/blocks/"+boID, nil, nil), http.StatusNotFound)
	b.block(anaID, boID)
	var blocked []social.Person
	want(t, "her list", ana.do("GET", "/api/social/blocks", nil, &blocked), http.StatusOK)
	if !slices.Equal(names(blocked), []string{"Bo"}) {
		t.Errorf("ana blocked %+v", blocked)
	}
	blocked = nil
	want(t, "his list", bo.do("GET", "/api/social/blocks", nil, &blocked), http.StatusOK)
	if len(blocked) != 0 {
		t.Errorf("bo blocked %+v", blocked)
	}
	var p profile
	want(t, "bo's profile", ana.do("GET", "/api/social/people/"+boID, nil, &p), http.StatusOK)
	if p.Relation != "blocked" || p.CanView {
		t.Errorf("bo, to ana = %+v", p)
	}

	want(t, "she asks him", ana.do("PUT", "/api/social/friends/"+boID, nil, nil), http.StatusBadRequest, "unblock_first")
	want(t, "he asks her", bo.do("PUT", "/api/social/friends/"+anaID, nil, nil), http.StatusOK)
	want(t, "he cheers her", bo.do("PUT", "/api/workouts/"+b.workout[anaID]+"/kudos", nil, nil), http.StatusNotFound)
	want(t, "she cheers him", ana.do("PUT", "/api/workouts/"+b.workout[boID]+"/kudos", nil, nil), http.StatusNotFound)
	if got := titles(b.app.sentPushes()); len(got) != 0 {
		t.Errorf("pushed %v", got)
	}
	if cs := connectionsOf(t, ana); len(cs.Incoming)+len(cs.Friends) != 0 {
		t.Errorf("ana's = %+v", cs)
	}
	if cs := connectionsOf(t, bo); !slices.Equal(names(cs.Outgoing), []string{"Ana"}) {
		t.Errorf("bo's = %+v", cs)
	}
	// What is public stays so, signed out.
	want(t, "signed out", b.app.client(t).do("GET", "/api/workouts/"+b.workout[anaID], nil, nil), http.StatusOK)

	want(t, "unblock", ana.do("DELETE", "/api/social/blocks/"+boID, nil, nil), http.StatusNoContent)
	for name, c := range map[string]*client{"ana": ana, "bo": bo} {
		if cs := connectionsOf(t, c); len(cs.Friends)+len(cs.Incoming)+len(cs.Outgoing) != 0 {
			t.Errorf("%s's, unblocked = %+v", name, cs)
		}
	}
	want(t, "he asks again", bo.do("PUT", "/api/social/friends/"+anaID, nil, nil), http.StatusOK)
	if got := titles(b.app.sentPushes()); !slices.Equal(got, []string{"https://web.push.apple.com/ana Bo wants to be friends"}) {
		t.Errorf("pushed %v", got)
	}
}

// Connected, a block made here is kipitid's, one made in another app applies here, and those made before linking go up
// with the friendships.
func TestJourneyKipitidBlocks(t *testing.T) {
	w := connected(t)
	ana, bo := w.signIn("sub-ana", "Ana"), w.signIn("sub-bo", "Bo")
	subscribe(t, ana, "https://web.push.apple.com/ana")
	anaID, boID := me(t, ana).ID, me(t, bo).ID
	if err := w.k.Befriend("sub-ana", "sub-bo", true); err != nil {
		t.Fatal(err)
	}
	w.pull()
	_ = w.app.sentPushes()
	want(t, "ana blocks bo", ana.do("PUT", "/api/social/blocks/"+boID, nil, nil), http.StatusNoContent)
	if bs := w.k.Blocks(); len(bs) != 1 || bs[0].Blocker != "sub-ana" || bs[0].Blocked != "sub-bo" || len(w.k.Friendships()) != 0 {
		t.Fatalf("kipitid's = %+v, %+v", bs, w.k.Friendships())
	}
	if cs := connectionsOf(t, bo); len(cs.Friends) != 0 {
		t.Errorf("bo's = %+v", cs)
	}
	want(t, "bo asks", bo.do("PUT", "/api/social/friends/"+anaID, nil, nil), http.StatusOK)
	w.pull()
	if got := titles(w.app.sentPushes()); len(got) != 0 || len(connectionsOf(t, ana).Incoming) != 0 {
		t.Errorf("pushed %v, ana's %+v", got, connectionsOf(t, ana))
	}
	// She unblocks him in another app; he blocks her there.
	if err := w.k.Unblock("sub-ana", "sub-bo"); err != nil {
		t.Fatal(err)
	}
	if err := w.k.Block("sub-bo", "sub-ana"); err != nil {
		t.Fatal(err)
	}
	w.pull()
	var p profile
	want(t, "ana, to bo", bo.do("GET", "/api/social/people/"+anaID, nil, &p), http.StatusOK)
	if p.Relation != "blocked" {
		t.Errorf("ana, to bo = %+v", p)
	}
	want(t, "bo, to ana", ana.do("GET", "/api/social/people/"+boID, nil, &p), http.StatusOK)
	if p.Relation != "none" || p.Visibility != "private" {
		t.Errorf("bo, to ana = %+v", p)
	}
}

func TestJourneyKipitidLinkTakesBlocks(t *testing.T) {
	alone := newTestApp(t, nil)
	admin := alone.setUp(t)
	ana := alone.join(t, admin, "ana@kipitfit.test", "Ana")
	cy := alone.join(t, admin, "cy@kipitfit.test", "Cy")
	anaID, cyID := me(t, ana).ID, me(t, cy).ID
	want(t, "ana blocks cy", ana.do("PUT", "/api/social/blocks/"+cyID, nil, nil), http.StatusNoContent)
	k := clienttest.NewKipitid(t, "kipitfit", oidcSecret)
	if err := linkOwed(alone.st, anaID, k.URL, "sub-ana"); err != nil {
		t.Fatal(err)
	}
	for s, name := range map[string]string{"sub-ana": "Ana", "sub-cy": "Cy"} {
		k.SetUser(kipitid.User{Subject: s, Name: name, Unit: "kg", Visibility: social.VisibilityFriends})
	}
	if err := k.Befriend("sub-ana", "sub-cy", true); err != nil {
		t.Fatal(err)
	}
	w := connectTo(t, k, alone.restarted(t, withOIDC(k.Provider, false)))
	w.pull()
	k.SignIn(&clienttest.User{Subject: "sub-cy", Email: "cy@kipitfit.test", Name: "Cy"})
	b := w.app.browser(t)
	b.visit(kipitid.StartPath)
	want(t, "cy links", b.do("POST", kipitid.LinkPath, map[string]string{"password": password}, nil), http.StatusOK)
	if bs := k.Blocks(); len(bs) != 1 || bs[0].Blocker != "sub-ana" || bs[0].Blocked != "sub-cy" || len(k.Friendships()) != 0 {
		t.Errorf("kipitid's = %+v, %+v", bs, k.Friendships())
	}
	w.pull()
	if cs := connectionsOf(t, b); len(cs.Friends) != 0 {
		t.Errorf("cy's = %+v", cs)
	}
}

// Someone's picture and avatar id, kipitid's, show wherever they do, to the signed-in; alone there is none.
func TestJourneyPictures(t *testing.T) {
	w := connected(t)
	ana, bo := w.signIn("sub-ana", "Ana"), w.signIn("sub-bo", "Bo")
	anaID := me(t, ana).ID
	w.k.SetUser(kipitid.User{Subject: "sub-ana", Name: "Ana", Unit: "kg", Visibility: social.VisibilityPublic, Picture: "v1"})
	if err := w.k.Befriend("sub-ana", "sub-bo", true); err != nil {
		t.Fatal(err)
	}
	w.pull()
	at := time.Date(2026, 11, 20, 18, 0, 0, 0, time.UTC)
	id := ids.New()
	finish(t, ana, id, "", libraryExercise(t, ana, "Barbell Squat").ID, at, set(100000, 5))
	want(t, "comment", ana.do("POST", "/api/workouts/"+id+"/comments", map[string]string{"body": "PB"}, nil), http.StatusCreated)
	for _, path := range []string{"/api/feed", "/api/workouts/" + id, "/api/workouts/" + id + "/comments", "/api/social/connections", "/api/social/people/" + anaID} {
		if r := bo.do("GET", path, nil, nil); !strings.Contains(r.String(), `"picture":"v1","avatarId":"sub-ana"`) {
			t.Errorf("%s lacks ana's picture or avatar id: %s", path, r)
		}
	}
	if r := ana.do("GET", "/api/me", nil, nil); !strings.Contains(r.String(), `"picture":"v1","avatarId":"sub-ana"`) {
		t.Errorf("me: %s", r)
	}
	src := "/api/social/people/" + anaID + "/picture?v="
	if r := bo.do("GET", src+"v1", nil, nil); r.status != http.StatusOK || r.header.Get("Content-Type") != "image/jpeg" || r.String() != string(clienttest.Picture("v1")) {
		t.Errorf("picture: %d %s %s", r.status, r.header, r)
	}
	want(t, "not hers", bo.do("GET", src+"v0", nil, nil), http.StatusNotFound)
	want(t, "signed out", w.app.client(t).do("GET", src+"v1", nil, nil), http.StatusUnauthorized, "signed_out")

	// Someone synced before the app kept avatar ids has theirs once it starts, with no change of theirs to sync.
	old, err := w.app.st.CreateUser(t.Context(), domain.User{Account: accounts.Account{Email: "old@kipitfit.test", Name: "Old"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.app.st.LinkIdentity(t.Context(), accounts.ExternalIdentity{UserID: old.ID, Issuer: w.k.URL, Subject: "sub-old"}); err != nil {
		t.Fatal(err)
	}
	w.app.restarted(t, withOIDC(w.k.Provider, false))
	if u, err := w.app.st.GetUser(t.Context(), old.ID); err != nil || u.AvatarID != "sub-old" {
		t.Errorf("old's avatar id = %q, %v", u.AvatarID, err)
	}

	alone := newTestApp(t, nil)
	admin := alone.setUp(t)
	want(t, "alone", admin.do("GET", "/api/social/people/"+me(t, admin).ID+"/picture?v=v1", nil, nil), http.StatusNotFound)
}
