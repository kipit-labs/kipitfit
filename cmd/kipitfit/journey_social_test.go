package main

import (
	"bytes"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/kipit-labs/kipitfit/internal/ids"
)

type person struct{ ID, Name string }

type profile struct {
	User       person
	Visibility string
	Relation   string
	CanView    bool
}

type sharedWorkout struct {
	ID              string
	Owner           *person
	Records         []record
	Kudos, Comments int
	Kudoed          bool
}

type comment struct {
	ID     string
	Author person
	Body   string
}

// Bo adds Ana by the ID she shares; once she accepts, Bo sees the workouts
// she shares with friends, read-only, but not a private one, and nothing
// after they unfriend.
func TestJourneyFriends(t *testing.T) {
	app := newTestApp(t, nil)
	admin := app.setUp(t)
	ana := app.join(t, admin, "ana@kipitfit.test", "Ana")
	bo := app.join(t, admin, "bo@kipitfit.test", "Bo")
	var anaMe, boMe user
	ana.do("GET", "/api/me", nil, &anaMe)
	bo.do("GET", "/api/me", nil, &boMe)

	var p profile
	want(t, "look Ana up", bo.do("GET", "/api/social/people/"+anaMe.ID, nil, &p), http.StatusOK)
	if p.User.Name != "Ana" || p.Relation != "none" || p.CanView || p.Visibility != "friends" {
		t.Fatalf("Ana as Bo sees her = %+v", p)
	}
	want(t, "request", bo.do("PUT", "/api/social/friends/"+anaMe.ID, nil, nil), http.StatusOK)
	var conns struct{ Friends, Incoming, Outgoing []person }
	ana.do("GET", "/api/social/connections", nil, &conns)
	if len(conns.Incoming) != 1 || conns.Incoming[0].ID != boMe.ID || len(conns.Friends) != 0 {
		t.Fatalf("Ana's connections = %+v", conns)
	}

	bench := libraryExercise(t, ana, "Barbell Squat")
	at := time.Date(2026, 11, 20, 18, 0, 0, 0, time.UTC)
	shared, private := ids.New(), ids.New()
	finish(t, ana, shared, "", bench.ID, at, set(100000, 5))
	finish(t, ana, private, "", bench.ID, at.Add(48*time.Hour), set(110000, 5))
	want(t, "make one private", ana.do("PUT", "/api/workouts/"+private, map[string]any{
		"title": "Legs", "visibility": "private", "startedAt": at.Add(48 * time.Hour), "endedAt": at.Add(49 * time.Hour),
		"exercises": []map[string]any{{"exerciseId": bench.ID, "sets": []map[string]any{set(110000, 5)}}},
	}, nil), http.StatusOK)
	want(t, "before Ana accepts", bo.do("GET", "/api/workouts/"+shared, nil, nil), http.StatusNotFound)

	want(t, "accept", ana.do("PUT", "/api/social/friends/"+boMe.ID, nil, nil), http.StatusOK)
	var w sharedWorkout
	want(t, "Ana's workout", bo.do("GET", "/api/workouts/"+shared, nil, &w), http.StatusOK)
	if w.Owner == nil || w.Owner.ID != anaMe.ID || w.Owner.Name != "Ana" {
		t.Errorf("owner = %+v", w.Owner)
	}
	want(t, "her private one", bo.do("GET", "/api/workouts/"+private, nil, nil), http.StatusNotFound)
	var page struct{ Workouts []sharedWorkout }
	want(t, "her history", bo.do("GET", "/api/users/"+anaMe.ID+"/workouts", nil, &page), http.StatusOK)
	if len(page.Workouts) != 1 || page.Workouts[0].ID != shared {
		t.Errorf("Bo sees %+v", page.Workouts)
	}
	// Ana still sees all of hers, the heavier one a record.
	page.Workouts = nil
	ana.do("GET", "/api/users/"+anaMe.ID+"/workouts", nil, &page)
	if len(page.Workouts) != 2 || page.Workouts[0].Owner != nil || len(page.Workouts[0].Records) == 0 {
		t.Errorf("Ana sees %+v", page.Workouts)
	}
	var feed struct {
		Workouts []sharedWorkout
		Next     string
	}
	want(t, "Bo's feed", bo.do("GET", "/api/feed", nil, &feed), http.StatusOK)
	if len(feed.Workouts) != 1 || feed.Workouts[0].ID != shared || feed.Workouts[0].Owner.Name != "Ana" || feed.Next != "" {
		t.Errorf("Bo's feed = %+v", feed)
	}
	feed.Workouts = nil
	ana.do("GET", "/api/feed", nil, &feed)
	if len(feed.Workouts) != 0 {
		t.Errorf("Ana's own workouts in her feed: %+v", feed.Workouts)
	}
	// Bo cheers; Ana sees it on her workout and answers.
	want(t, "kudos", bo.do("PUT", "/api/workouts/"+shared+"/kudos", nil, nil), http.StatusNoContent)
	var c comment
	want(t, "comment", bo.do("POST", "/api/workouts/"+shared+"/comments", map[string]string{"body": "Deep squats!"}, &c), http.StatusCreated)
	want(t, "comment on her private one", bo.do("POST", "/api/workouts/"+private+"/comments", map[string]string{"body": "?"}, nil), http.StatusNotFound)
	w = sharedWorkout{}
	ana.do("GET", "/api/workouts/"+shared, nil, &w)
	if w.Kudos != 1 || w.Comments != 1 || w.Kudoed {
		t.Errorf("Ana's workout: %+v", w)
	}
	want(t, "answer", ana.do("POST", "/api/workouts/"+shared+"/comments", map[string]string{"body": "Thanks Bo"}, nil), http.StatusCreated)
	var cs []comment
	want(t, "comments", bo.do("GET", "/api/workouts/"+shared+"/comments", nil, &cs), http.StatusOK)
	if len(cs) != 2 || cs[0].Author.Name != "Bo" || cs[1].Body != "Thanks Bo" {
		t.Errorf("comments = %+v", cs)
	}
	want(t, "Bo deletes Ana's", bo.do("DELETE", "/api/workouts/"+shared+"/comments/"+cs[1].ID, nil, nil), http.StatusNotFound)
	want(t, "Bo deletes his", bo.do("DELETE", "/api/workouts/"+shared+"/comments/"+c.ID, nil, nil), http.StatusNoContent)

	want(t, "Bo edits it", bo.do("PUT", "/api/workouts/"+shared, map[string]any{
		"title": "Mine", "startedAt": at, "endedAt": at.Add(time.Hour),
		"exercises": []map[string]any{{"exerciseId": bench.ID, "sets": []map[string]any{set(1000, 1)}}},
	}, nil), http.StatusNotFound)

	want(t, "unfriend", bo.do("DELETE", "/api/social/friends/"+anaMe.ID, nil, nil), http.StatusNoContent)
	want(t, "after unfriending", bo.do("GET", "/api/workouts/"+shared, nil, nil), http.StatusNotFound)
	feed.Workouts = nil
	bo.do("GET", "/api/feed", nil, &feed)
	if len(feed.Workouts) != 0 {
		t.Errorf("Bo's feed after unfriending: %+v", feed.Workouts)
	}
}

// A public workout opens for anyone with its link, signed out too, with a
// link preview (Open Graph tags and a PNG card); nothing else of the owner's
// does, and signed out nobody can act on it.
func TestJourneyPublicLink(t *testing.T) {
	app := newTestApp(t, nil)
	admin := app.setUp(t)
	ana := app.join(t, admin, "ana@kipitfit.test", "Ana")
	var anaMe user
	ana.do("GET", "/api/me", nil, &anaMe)
	squat := libraryExercise(t, ana, "Barbell Squat")
	at := time.Date(2026, 11, 20, 18, 0, 0, 0, time.UTC)
	public, friends := ids.New(), ids.New()
	want(t, "public workout", ana.do("PUT", "/api/workouts/"+public, map[string]any{
		"title": "Heavy <legs>", "visibility": "public", "startedAt": at, "endedAt": at.Add(65 * time.Minute),
		"exercises": []map[string]any{{"exerciseId": squat.ID, "sets": []map[string]any{set(100000, 5), set(100000, 5)}}},
	}, nil), http.StatusOK)
	finish(t, ana, friends, "", squat.ID, at.Add(time.Hour*48), set(80000, 5))
	want(t, "comment", ana.do("POST", "/api/workouts/"+public+"/comments", map[string]string{"body": "PB day"}, nil), http.StatusCreated)

	anon := app.client(t)
	var w sharedWorkout
	want(t, "signed out, public", anon.do("GET", "/api/workouts/"+public, nil, &w), http.StatusOK)
	if w.Owner == nil || w.Owner.Name != "Ana" || w.Comments != 1 {
		t.Errorf("public workout = %+v", w)
	}
	want(t, "signed out, friends only", anon.do("GET", "/api/workouts/"+friends, nil, nil), http.StatusNotFound)
	var cs []comment
	want(t, "signed out, comments", anon.do("GET", "/api/workouts/"+public+"/comments", nil, &cs), http.StatusOK)
	if len(cs) != 1 {
		t.Errorf("comments = %+v", cs)
	}
	// Her profile shares with friends only: signed out, there is none to see.
	want(t, "signed out, profile", anon.do("GET", "/api/social/people/"+anaMe.ID, nil, nil), http.StatusNotFound, "not_found")
	var page struct{ Workouts []sharedWorkout }
	anon.do("GET", "/api/users/"+anaMe.ID+"/workouts", nil, &page)
	if len(page.Workouts) != 1 || page.Workouts[0].ID != public {
		t.Errorf("signed out sees %+v", page.Workouts)
	}
	want(t, "signed out, kudos", anon.do("PUT", "/api/workouts/"+public+"/kudos", nil, nil), http.StatusUnauthorized, "signed_out")
	want(t, "signed out, comment", anon.do("POST", "/api/workouts/"+public+"/comments", map[string]string{"body": "hi"}, nil), http.StatusUnauthorized, "signed_out")
	want(t, "signed out, feed", anon.do("GET", "/api/feed", nil, nil), http.StatusUnauthorized, "signed_out")

	// The link preview, what chat apps show.
	r := anon.do("GET", "/workouts/"+public, nil, nil)
	html := r.String()
	for _, tag := range []string{
		`<meta property="og:title" content="Heavy &lt;legs&gt;" />`,
		`<meta property="og:url" content="http://kipitfit.test/workouts/` + public + `" />`,
		`<meta property="og:image" content="http://kipitfit.test/api/workouts/` + public + `/card.png" />`,
		`Ana · Fri, Nov 20, 2026 · 1:05:00 · 1,000 kg · 2 sets`,
	} {
		if !strings.Contains(html, tag) {
			t.Errorf("page lacks %s:\n%s", tag, html)
		}
	}
	if r.status != http.StatusOK || strings.Contains(html, "<legs>") {
		t.Errorf("page: %d %s", r.status, html)
	}
	if html := anon.do("GET", "/workouts/"+friends, nil, nil).String(); strings.Contains(html, "og:title") {
		t.Errorf("a friends-only workout's page has a preview: %s", html)
	}
	card := anon.do("GET", "/api/workouts/"+public+"/card.png", nil, nil)
	if card.status != http.StatusOK || card.header.Get("Content-Type") != "image/png" || !bytes.HasPrefix(card.body, []byte("\x89PNG")) {
		t.Errorf("card: %d %s", card.status, card.header)
	}
	want(t, "friends-only card", anon.do("GET", "/api/workouts/"+friends+"/card.png", nil, nil), http.StatusNotFound)
}
