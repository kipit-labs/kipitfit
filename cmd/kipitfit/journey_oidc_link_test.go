package main

import (
	"encoding/json"
	"net/http"
	"testing"

	kipitid "github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/client/clienttest"

	"github.com/kipit-labs/kipitfit/internal/infrastructure/passkeys/passkeystest"
)

type linkedUser struct {
	user
	Subject string
}

// Bo joined before kipitid. His first sign-in there with the same email links nothing by itself: he proves the account
// is his with its password, once, and from then on signs in at kipitid only, as the same account with its workouts.
func TestJourneyOIDCLink(t *testing.T) {
	idp := clienttest.New(t, "kipitfit", oidcSecret)
	app := newTestAppWith(t, nil, withOIDC(idp, false))
	admin := app.setUp(t)
	bo := app.join(t, admin, "bo@kipitfit.test", "Bo")
	var before user
	want(t, "bo", bo.do("GET", "/api/me", nil, &before), http.StatusOK)

	idp.SignIn(&clienttest.User{Subject: "sub-bo", Email: "Bo@kipitfit.test", Name: "Bo at kipitid"})
	b := app.browser(t)
	if at := b.visit(kipitid.StartPath + "?next=/history"); at.String() != appURL+"/link-account" {
		t.Fatalf("landed on %s", at)
	}
	want(t, "me, before linking", b.do("GET", "/api/me", nil, nil), http.StatusUnauthorized, "signed_out")
	var pending struct{ Email string }
	want(t, "pending", b.do("GET", kipitid.LinkPath, nil, &pending), http.StatusOK)
	if pending.Email != "bo@kipitfit.test" {
		t.Errorf("pending = %+v", pending)
	}
	want(t, "another browser's", app.browser(t).do("GET", kipitid.LinkPath, nil, nil), http.StatusBadRequest, "link_expired")
	want(t, "a wrong password", b.do("POST", kipitid.LinkPath, map[string]string{"password": "not my password"}, nil),
		http.StatusUnauthorized, "invalid_credentials")
	var me linkedUser
	want(t, "link", b.do("POST", kipitid.LinkPath, map[string]string{"password": password}, &me), http.StatusOK)
	if me.ID != before.ID || me.Name != "Bo" || me.Subject != "sub-bo" {
		t.Fatalf("linked as %+v, want %s", me, before.ID)
	}
	want(t, "link again", b.do("POST", kipitid.LinkPath, map[string]string{"password": password}, nil), http.StatusBadRequest, "link_expired")
	// His password session from before ended: whoever else had the password is out.
	want(t, "his old session", bo.do("GET", "/api/me", nil, nil), http.StatusUnauthorized, "signed_out")

	// His password no longer signs in: the account is kipitid's now.
	want(t, "password sign-in", app.client(t).do("POST", "/api/auth/login", map[string]string{"email": "bo@kipitfit.test", "password": password}, nil),
		http.StatusUnauthorized, "invalid_credentials")
	want(t, "passkeys", b.do("GET", "/api/passkeys", nil, nil), http.StatusForbidden, "passkeys_at_provider")

	// Signing out signs out of kipitid too; his next sign-in there finds his account at once.
	var out struct{ Redirect string }
	want(t, "sign out", b.do("POST", "/api/auth/logout", nil, &out), http.StatusOK)
	b.visit(out.Redirect)
	idp.SignIn(&clienttest.User{Subject: "sub-bo", Email: "bo@kipitfit.test"})
	phone := app.browser(t)
	if at := phone.visit(kipitid.StartPath + "?next=/history"); at.String() != appURL+"/history" {
		t.Fatalf("signed in again, landed on %s", at)
	}
	var again user
	want(t, "me again", phone.do("GET", "/api/me", nil, &again), http.StatusOK)
	if again.ID != before.ID {
		t.Errorf("signed in again as %+v", again)
	}
	want(t, "delete without his old password", phone.do("DELETE", "/api/me", map[string]string{"password": ""}, nil), http.StatusNoContent)
}

// A passkey of the account links it as its password does, with local login off too; not linking leaves the account
// as it was, and guesses at its password count against the address like failed sign-ins.
func TestJourneyOIDCLinkPasskey(t *testing.T) {
	idp := clienttest.New(t, "kipitfit", oidcSecret)
	app := newTestAppWith(t, nil, withOIDC(idp, false))
	admin := app.setUp(t)
	var p passkeyPrompt
	want(t, "begin", admin.do("POST", "/api/passkeys/begin", map[string]string{"password": password}, &p), http.StatusOK)
	key := passkeystest.New(appURL)
	answer, err := key.Create(p.Options)
	if err != nil {
		t.Fatal(err)
	}
	want(t, "add", admin.do("POST", "/api/passkeys", map[string]any{"ceremony": p.Ceremony, "name": "iPhone", "credential": json.RawMessage(answer)}, nil),
		http.StatusCreated)

	idp.SignIn(&clienttest.User{Subject: "sub-admin", Email: "admin@kipitfit.test", Groups: []string{"kipitfit:admin"}})
	b := app.browser(t)
	b.visit(kipitid.StartPath)
	want(t, "don't link", b.do("DELETE", kipitid.LinkPath, nil, nil), http.StatusNoContent)
	want(t, "pending after", b.do("GET", kipitid.LinkPath, nil, nil), http.StatusBadRequest, "link_expired")
	want(t, "the admin still in", admin.do("GET", "/api/admin/users", nil, nil), http.StatusOK)

	// With local login off, the page still offers the passkey: it links, it doesn't sign in.
	b = app.restarted(t, withOIDC(idp, true)).browser(t)
	b.visit(kipitid.StartPath)
	var pending struct{ Passkeys bool }
	want(t, "pending, local login off", b.do("GET", kipitid.LinkPath, nil, &pending), http.StatusOK)
	if !pending.Passkeys {
		t.Error("no passkey to link with, local login off")
	}
	want(t, "begin linking", b.do("POST", kipitid.LinkPath+"/passkey/begin", nil, &p), http.StatusOK)
	if answer, err = key.Get(p.Options); err != nil {
		t.Fatal(err)
	}
	var me linkedUser
	want(t, "link with the passkey", b.do("POST", kipitid.LinkPath+"/passkey", map[string]any{"ceremony": p.Ceremony, "credential": json.RawMessage(answer)}, &me),
		http.StatusOK)
	if me.Email != "admin@kipitfit.test" || me.Subject != "sub-admin" || !me.IsAdmin {
		t.Errorf("linked as %+v", me)
	}
	want(t, "the passkey after", passkeySignIn(t, app.client(t), key), http.StatusUnauthorized, "passkey_unknown")
}

// Guesses at the password of an account to link count against the address, the same limit as failed sign-ins: 4
// of them and 6 wrong passwords at sign-in reach it (the account's own limit is in oidc_link_test.go).
func TestJourneyOIDCLinkLimited(t *testing.T) {
	idp := clienttest.New(t, "kipitfit", oidcSecret)
	app := newTestAppWith(t, nil, withOIDC(idp, false))
	app.setUp(t)
	idp.SignIn(&clienttest.User{Subject: "sub-admin", Email: "admin@kipitfit.test"})
	b := app.browser(t)
	b.visit(kipitid.StartPath)
	for range 4 {
		want(t, "a guess", b.do("POST", kipitid.LinkPath, map[string]string{"password": "not my password"}, nil), http.StatusUnauthorized)
	}
	for range 6 {
		want(t, "a wrong password", b.do("POST", "/api/auth/login", map[string]string{"email": "someone@kipitfit.test", "password": "a guess"}, nil),
			http.StatusUnauthorized)
	}
	want(t, "over the limit", b.do("POST", kipitid.LinkPath, map[string]string{"password": password}, nil), http.StatusTooManyRequests, "too_many_attempts")
	want(t, "password sign-in", app.client(t).do("POST", "/api/auth/login", map[string]string{"email": "admin@kipitfit.test", "password": password}, nil),
		http.StatusTooManyRequests, "too_many_attempts")
}

// Turning local login off ends what passwords signed in: a session from before signs no one in, on a restart with
// KIPITFIT_LOCAL_LOGIN=false.
func TestJourneyOIDCLocalOffEndsPasswordSessions(t *testing.T) {
	idp := clienttest.New(t, "kipitfit", oidcSecret)
	app := newTestAppWith(t, nil, withOIDC(idp, false))
	admin := app.setUp(t)
	want(t, "me", admin.do("GET", "/api/me", nil, nil), http.StatusOK)
	admin.base = app.restarted(t, withOIDC(idp, true)).url
	want(t, "me after the restart", admin.do("GET", "/api/me", nil, nil), http.StatusUnauthorized, "signed_out")
}
