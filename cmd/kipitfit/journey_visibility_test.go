package main

import (
	"net/http"
	"testing"

	kipitid "github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/social"
)

// Who sees the workouts follows kipitid, or is kipitfit's own choice, which kipitid neither hears of nor changes.
func TestJourneyVisibilityPerApp(t *testing.T) {
	w := connected(t)
	ana := w.signIn("sub-ana", "Ana")
	atKipitid := func(v social.Visibility) {
		w.k.SetUser(kipitid.User{Subject: "sub-ana", Name: "Ana", Unit: "kg", Visibility: v})
		w.pull()
	}
	type visibility struct{ Visibility, KipitidVisibility, VisibilityFrom string }
	is := func(when string, want visibility) {
		t.Helper()
		var got visibility
		if ana.do("GET", "/api/me", nil, &got); got != want {
			t.Errorf("%s: %+v, want %+v", when, got, want)
		}
	}
	atKipitid(social.VisibilityPublic)
	is("following", visibility{"public", "public", "kipitid"})
	want(t, "her own", ana.do("PATCH", "/api/me", map[string]any{"visibility": "private"}, nil), http.StatusOK)
	if u, _ := w.k.User("sub-ana"); u.Visibility != social.VisibilityPublic {
		t.Errorf("at kipitid: %+v", u)
	}
	atKipitid(social.VisibilityFriends)
	is("her own", visibility{"private", "friends", "app"})
	want(t, "unknown", ana.do("PATCH", "/api/me", map[string]any{"visibility": "everyone"}, nil), http.StatusBadRequest, "visibility_invalid")
	want(t, "as kipitid", ana.do("PATCH", "/api/me", map[string]any{"visibility": nil}, nil), http.StatusOK)
	is("following again", visibility{"friends", "friends", "kipitid"})
}

// Someone new to kipitid can sign in here before the sync brings them: they follow kipitid like anyone else, to private
// as to public, from the first sync on.
func TestJourneyVisibilitySignedInBeforeTheSync(t *testing.T) {
	w := connected(t)
	w.pull() // the first snapshot, without them
	all := []social.Visibility{social.VisibilityPrivate, social.VisibilityFriends, social.VisibilityPublic}
	for _, first := range all {
		for _, then := range all {
			subject := "sub-" + string(first) + "-" + string(then)
			ana := w.signInAgain(subject)
			for _, v := range []social.Visibility{first, then} {
				w.k.SetUser(kipitid.User{Subject: subject, Name: "Ana", Unit: "kg", Visibility: v})
				w.pull()
				var got struct{ Visibility, KipitidVisibility, VisibilityFrom string }
				want(t, "me", ana.do("GET", "/api/me", nil, &got), http.StatusOK)
				if got.Visibility != string(v) || got.KipitidVisibility != string(v) || got.VisibilityFrom != "kipitid" {
					t.Errorf("%s, now %s: %+v", subject, v, got)
				}
			}
		}
	}
}
