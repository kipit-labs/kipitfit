package main

import (
	"net/http"
	"testing"

	"github.com/kipit-labs/kipitid/client/clienttest"
)

// The only admin, linked to kipitid and connected, deletes their account: they leave kipitfit as any linked account
// does, with no last-admin rule holding them back (users.Repo leaves rather than deletes). kipitid's groups name
// kipitfit's admins at each sign-in, so the admin pages aren't lost: whoever kipitid makes admin is one, the person who
// left too when they come back, and no member became one meanwhile.
func TestJourneyKipitidOnlyAdminLeaves(t *testing.T) {
	w := connected(t)
	w.person("sub-ana", "Ana")
	asAdmin := func() *client {
		return w.signInFrom(&clienttest.User{Subject: "sub-ana", Groups: []string{"kipitfit:admin"}, AMR: []string{"pwd", "mfa"}})
	}
	admin, bo := asAdmin(), w.signIn("sub-bo", "Bo")
	want(t, "admin pages", admin.do("GET", "/api/admin/users", nil, nil), http.StatusOK)

	want(t, "the only admin leaves", admin.do("DELETE", "/api/me", map[string]string{"password": ""}, nil), http.StatusNoContent)
	want(t, "signed out", admin.do("GET", "/api/me", nil, nil), http.StatusUnauthorized, "signed_out")
	if _, ok := w.k.User("sub-ana"); !ok {
		t.Error("kipitid's account is gone")
	}
	want(t, "bo, a member still", bo.do("GET", "/api/admin/users", nil, nil), http.StatusForbidden)
	want(t, "admin again, back from kipitid", asAdmin().do("GET", "/api/admin/users", nil, nil), http.StatusOK)
}
