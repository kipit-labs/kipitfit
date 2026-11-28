package main

import (
	"net/http"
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
	want(t, "look Ana up", bo.do("GET", "/api/users/"+anaMe.ID, nil, &p), http.StatusOK)
	if p.User.Name != "Ana" || p.Relation != "none" || p.CanView || p.Visibility != "friends" {
		t.Fatalf("Ana as Bo sees her = %+v", p)
	}
	want(t, "request", bo.do("PUT", "/api/friends/"+anaMe.ID, nil, nil), http.StatusOK)
	var conns struct{ Friends, Incoming, Outgoing []person }
	ana.do("GET", "/api/friends", nil, &conns)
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

	want(t, "accept", ana.do("PUT", "/api/friends/"+boMe.ID, nil, nil), http.StatusOK)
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

	want(t, "unfriend", bo.do("DELETE", "/api/friends/"+anaMe.ID, nil, nil), http.StatusNoContent)
	want(t, "after unfriending", bo.do("GET", "/api/workouts/"+shared, nil, nil), http.StatusNotFound)
	feed.Workouts = nil
	bo.do("GET", "/api/feed", nil, &feed)
	if len(feed.Workouts) != 0 {
		t.Errorf("Bo's feed after unfriending: %+v", feed.Workouts)
	}
}
