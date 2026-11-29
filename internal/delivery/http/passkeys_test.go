package http

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/kipit-labs/kipitfit/internal/infrastructure/passkeys/passkeystest"
)

type prompt struct {
	Ceremony string
	Options  json.RawMessage
}

// signInWithPasskey runs the discoverable sign-in with a's passkey.
func signInWithPasskey(t *testing.T, api *API, a *passkeystest.Authenticator) (status int, cookie, errCode string) {
	t.Helper()
	w := do(api, "POST", "/api/auth/passkey/begin", "{}", "", "")
	var p prompt
	if _ = json.Unmarshal(w.Body.Bytes(), &p); w.Code != http.StatusOK {
		t.Fatalf("begin: %d %s", w.Code, w.Body)
	}
	answer, err := a.Get(p.Options)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]any{"ceremony": p.Ceremony, "credential": json.RawMessage(answer)})
	w = do(api, "POST", "/api/auth/passkey/finish", string(body), "", "")
	if w.Code != http.StatusOK {
		return w.Code, "", code(t, w)
	}
	return w.Code, session(t, w), ""
}

// A member adds a passkey with their password, signs in with it alone, and deletes it; no one else sees or deletes it.
func TestPasskeysAPI(t *testing.T) {
	a := newAPI(t)
	admin, friend := twoSessions(t, a)
	var st struct{ Passkeys bool }
	if w := do(a, "GET", "/api/auth/state", "", "", ""); json.Unmarshal(w.Body.Bytes(), &st) != nil || !st.Passkeys {
		t.Errorf("state: %s", w.Body)
	}
	if w := do(a, "POST", "/api/passkeys/begin", `{"password":"nope"}`, admin, ""); w.Code != http.StatusBadRequest || code(t, w) != "wrong_password" {
		t.Errorf("wrong password: %d %s", w.Code, w.Body)
	}
	w := do(a, "POST", "/api/passkeys/begin", `{"password":"correct horse"}`, admin, "")
	var p prompt
	if _ = json.Unmarshal(w.Body.Bytes(), &p); w.Code != http.StatusOK || p.Ceremony == "" {
		t.Fatalf("begin: %d %s", w.Code, w.Body)
	}
	key := passkeystest.New("http://example.com")
	answer, err := key.Create(p.Options)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]any{"ceremony": p.Ceremony, "name": "Phone", "credential": json.RawMessage(answer)})
	w = do(a, "POST", "/api/passkeys", string(body), admin, "")
	var added struct{ ID, Name string }
	if _ = json.Unmarshal(w.Body.Bytes(), &added); w.Code != http.StatusCreated || added.Name != "Phone" {
		t.Fatalf("add: %d %s", w.Code, w.Body)
	}
	var list []struct{ ID, Name, LastUsedAt string }
	if w := do(a, "GET", "/api/passkeys", "", friend, ""); json.Unmarshal(w.Body.Bytes(), &list) != nil || len(list) != 0 {
		t.Errorf("friend's passkeys: %s", w.Body)
	}

	status, cookie, _ := signInWithPasskey(t, a, key)
	if w := do(a, "GET", "/api/me", "", cookie, ""); status != http.StatusOK || w.Code != http.StatusOK || !json.Valid(w.Body.Bytes()) {
		t.Fatalf("signed in with the passkey: %d, me %d", status, w.Code)
	}
	if w := do(a, "GET", "/api/passkeys", "", admin, ""); json.Unmarshal(w.Body.Bytes(), &list) != nil || len(list) != 1 || list[0].LastUsedAt == "" {
		t.Errorf("after use: %s", w.Body)
	}
	if w := do(a, "POST", "/api/auth/passkey/finish", `{"ceremony":"nope","credential":{}}`, "", ""); w.Code != http.StatusUnauthorized || code(t, w) != "passkey_unknown" {
		t.Errorf("no ceremony: %d %s", w.Code, w.Body)
	}

	if w := do(a, "DELETE", "/api/passkeys/"+added.ID, "", friend, ""); w.Code != http.StatusNotFound {
		t.Errorf("friend deletes it: %d", w.Code)
	}
	if w := do(a, "DELETE", "/api/passkeys/"+added.ID, "", admin, ""); w.Code != http.StatusNoContent {
		t.Fatalf("delete: %d %s", w.Code, w.Body)
	}
	if status, _, c := signInWithPasskey(t, a, key); status != http.StatusUnauthorized || c != "passkey_unknown" {
		t.Errorf("the deleted passkey: %d %s", status, c)
	}
}
