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
