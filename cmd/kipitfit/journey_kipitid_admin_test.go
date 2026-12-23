package main

import (
	"net/http"
	"testing"

	"github.com/kipit-labs/kipitid/client/clienttest"

	"github.com/kipit-labs/kipitfit/internal/config"
)

// The only admin, kipitid's and connected, can't leave kipitfit: kipitid could make no one else admin, and the admin
// pages would be lost (last_admin). Once kipitid makes another admin, they leave as any linked account does, and come
// back admin when they sign in again.
func TestJourneyKipitidLastAdminLeaves(t *testing.T) {
	w := connected(t)
	w.person("sub-ana", "Ana")
	asAdmin := func(subject string) *client {
		return w.signInFrom(&clienttest.User{Subject: subject, Groups: []string{"kipitfit:admin"}, AMR: []string{"pwd", "mfa"}})
	}
	admin, bo := asAdmin("sub-ana"), w.signIn("sub-bo", "Bo")
	want(t, "admin pages", admin.do("GET", "/api/admin/users", nil, nil), http.StatusOK)
	want(t, "bo, a member", bo.do("GET", "/api/admin/users", nil, nil), http.StatusForbidden)
	want(t, "the only admin leaves", admin.do("DELETE", "/api/me", map[string]string{"password": ""}, nil),
		http.StatusConflict, "last_admin")

	want(t, "bo, made admin at kipitid", asAdmin("sub-bo").do("GET", "/api/admin/users", nil, nil), http.StatusOK)
	want(t, "ana leaves", admin.do("DELETE", "/api/me", map[string]string{"password": ""}, nil), http.StatusNoContent)
	want(t, "signed out", admin.do("GET", "/api/me", nil, nil), http.StatusUnauthorized, "signed_out")
	if _, ok := w.k.User("sub-ana"); !ok {
		t.Error("kipitid's account is gone")
	}
	want(t, "admin again, back from kipitid", asAdmin("sub-ana").do("GET", "/api/admin/users", nil, nil), http.StatusOK)
}

// An admin of kipitid's whose sign-in there passed no second factor is one here with KIPITFIT_ADMIN_MFA=false only; a
// member stays one either way.
func TestJourneyKipitidAdminMFA(t *testing.T) {
	for _, optional := range []bool{false, true} {
		k := clienttest.NewKipitid(t, "kipitfit", oidcSecret)
		oidc := withOIDC(k.Provider, true)
		w := connectTo(t, k, newTestAppWith(t, nil, func(c *config.Config) { oidc(c); c.AdminMFAOptional = optional }))
		w.person("sub-ana", "Ana")
		ana := w.signInFrom(&clienttest.User{Subject: "sub-ana", Groups: []string{"kipitfit:admin"}, AMR: []string{"pwd"}})
		if r := ana.do("GET", "/api/admin/users", nil, nil); optional {
			want(t, "optional", r, http.StatusOK)
		} else {
			want(t, "required", r, http.StatusForbidden, "provider_mfa_required")
		}
		want(t, "a member", w.signIn("sub-bo", "Bo").do("GET", "/api/admin/users", nil, nil), http.StatusForbidden, "admin_only")
	}
}
