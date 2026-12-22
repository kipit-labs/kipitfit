package main

import (
	"net/http"
	"testing"

	kipitid "github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/client/clienttest"
	"github.com/kipit-labs/kipitid/social"
)

// Friends on kipitfit, one still asking the other at kipitid: the link's import makes them friends there too, and what
// it brings back isn't pushed a second time. What happens after the link is.
func TestJourneyKipitidLinkPushesNothingAgain(t *testing.T) {
	alone := newTestApp(t, nil)
	admin := alone.setUp(t)
	ana := alone.join(t, admin, "ana@kipitfit.test", "Ana")
	cy := alone.join(t, admin, "cy@kipitfit.test", "Cy")
	anaID, cyID := me(t, ana).ID, me(t, cy).ID
	want(t, "cy asks ana", cy.do("PUT", "/api/social/friends/"+anaID, nil, nil), http.StatusOK)
	want(t, "ana accepts", ana.do("PUT", "/api/social/friends/"+cyID, nil, nil), http.StatusOK)
	subscribe(t, ana, "https://web.push.apple.com/ana")

	k := clienttest.NewKipitid(t, "kipitfit", oidcSecret)
	if err := linkOwed(alone.st, anaID, k.URL, "sub-ana"); err != nil {
		t.Fatal(err)
	}
	for s, name := range map[string]string{"sub-ana": "Ana", "sub-cy": "Cy", "sub-di": "Di"} {
		k.SetUser(kipitid.User{Subject: s, Name: name, Unit: "kg", Visibility: social.VisibilityFriends})
	}
	if err := k.Befriend("sub-ana", "sub-cy", false); err != nil {
		t.Fatal(err)
	}
	w := connectTo(t, k, alone.restarted(t, withOIDC(k.Provider, false)))
	w.pull()
	_ = w.app.sentPushes()

	k.SignIn(&clienttest.User{Subject: "sub-cy", Email: "cy@kipitfit.test", Name: "Cy"})
	b := w.app.browser(t)
	b.visit(kipitid.StartPath)
	want(t, "link", b.do("POST", kipitid.LinkPath, map[string]string{"password": password}, nil), http.StatusOK)
	if fs := k.Friendships(); len(fs) != 1 || fs[0].Requester != "sub-ana" || !fs[0].Accepted {
		t.Fatalf("kipitid's = %+v", fs)
	}
	w.pull()
	if got := titles(w.app.sentPushes()); len(got) != 0 {
		t.Errorf("the link pushed %v", got)
	}

	if err := k.Befriend("sub-di", "sub-ana", false); err != nil {
		t.Fatal(err)
	}
	w.pull()
	if got := titles(w.app.sentPushes()); len(got) != 1 {
		t.Errorf("di's request pushed %v", got)
	}
}
