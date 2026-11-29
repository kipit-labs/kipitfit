package main

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/kipit-labs/kipitfit/internal/infrastructure/passkeys/passkeystest"
)

type passkeyPrompt struct {
	Ceremony string
	Options  json.RawMessage
}

// passkeySignIn signs c in with key's passkey alone, no email.
func passkeySignIn(t *testing.T, c *client, key *passkeystest.Authenticator) response {
	t.Helper()
	var p passkeyPrompt
	want(t, "begin sign-in", c.do("POST", "/api/auth/passkey/begin", map[string]string{}, &p), http.StatusOK)
	answer, err := key.Get(p.Options)
	if err != nil {
		t.Fatal(err)
	}
	return c.do("POST", "/api/auth/passkey/finish", map[string]any{"ceremony": p.Ceremony, "credential": json.RawMessage(answer)}, nil)
}

// Ana adds a passkey on her phone with her password, then signs in with it alone on a fresh browser; once she leaves,
// it signs no one in.
func TestJourneyPasskeys(t *testing.T) {
	app := newTestApp(t, nil)
	admin := app.setUp(t)
	ana := app.join(t, admin, "ana@kipitfit.test", "Ana")

	var p passkeyPrompt
	want(t, "begin", ana.do("POST", "/api/passkeys/begin", map[string]string{"password": password}, &p), http.StatusOK)
	key := passkeystest.New("http://kipitfit.test")
	answer, err := key.Create(p.Options)
	if err != nil {
		t.Fatal(err)
	}
	var added struct{ ID, Name string }
	want(t, "add", ana.do("POST", "/api/passkeys", map[string]any{"ceremony": p.Ceremony, "name": "iPhone", "credential": json.RawMessage(answer)}, &added),
		http.StatusCreated)

	fresh := app.client(t)
	var me user
	if r := passkeySignIn(t, fresh, key); r.status != http.StatusOK || json.Unmarshal(r.body, &me) != nil || me.Email != "ana@kipitfit.test" {
		t.Fatalf("passkey sign-in: %d %s", r.status, r)
	}
	var sessions []signedIn
	want(t, "her sessions", fresh.do("GET", "/api/sessions", nil, &sessions), http.StatusOK)
	if len(sessions) != 2 {
		t.Errorf("sessions = %+v", sessions)
	}
	var keys []struct{ Name, LastUsedAt string }
	want(t, "her passkeys", fresh.do("GET", "/api/passkeys", nil, &keys), http.StatusOK)
	if len(keys) != 1 || keys[0].Name != "iPhone" || keys[0].LastUsedAt == "" {
		t.Errorf("passkeys = %+v", keys)
	}

	want(t, "she leaves", fresh.do("DELETE", "/api/me", map[string]string{"password": password}, nil), http.StatusNoContent)
	want(t, "her passkey after", passkeySignIn(t, app.client(t), key), http.StatusUnauthorized, "passkey_unknown")
}
