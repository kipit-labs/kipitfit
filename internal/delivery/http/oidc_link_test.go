package http

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"testing"

	"github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/client/clienttest"

	"github.com/kipit-labs/kipitfit/internal/config"
	"github.com/kipit-labs/kipitfit/internal/infrastructure/passkeys/passkeystest"
)

// linkPending signs ana@b.c in at the provider, whose email has an account made here, in a new browser: it lands on
// the link page, signed in nowhere yet.
func linkPending(t *testing.T, srv string, idp *clienttest.Provider) *http.Client {
	t.Helper()
	idp.SignIn(&clienttest.User{Subject: "sub-ana", Email: "Ana@b.c", Name: "Ana at kipitid", Groups: []string{"kipitfit:admin"}})
	b := newBrowser()
	if at := browse(t, b, srv+client.StartPath+"?next=/history"); at.Path != "/link-account" {
		t.Fatalf("landed on %s", at)
	}
	return b
}

func sessionOf(b *http.Client, srv string) string {
	u, _ := url.Parse(srv)
	for _, c := range b.Jar.Cookies(u) {
		if c.Name == sessionCookie {
			return c.Value
		}
	}
	return ""
}

// The provider's sign-in with the email of an account made here waits, in this browser only, for its password: a
// wrong one keeps it waiting, the right one links the account and signs it in, once.
func TestOIDCLink(t *testing.T) {
	srv, a, idp := oidcServer(t, false)
	do(a, "POST", "/api/auth/setup", `{"setupToken":"setup","email":"ana@b.c","name":"Ana","password":"correct horse"}`, "", "")
	b := linkPending(t, srv.URL, idp)
	if sessionOf(b, srv.URL) != "" {
		t.Fatal("signed in before linking")
	}
	if status, body := call(t, b, "GET", srv.URL+client.LinkPath, ""); status != http.StatusOK || body != `{"email":"ana@b.c","passkeys":true}`+"\n" {
		t.Errorf("pending: %d %s", status, body)
	}
	if status, body := call(t, newBrowser(), "GET", srv.URL+client.LinkPath, ""); status != http.StatusBadRequest || !strings.Contains(body, "link_expired") {
		t.Errorf("another browser's: %d %s", status, body)
	}
	if status, body := call(t, b, "POST", srv.URL+client.LinkPath, `{"password":"not my password"}`); status != http.StatusUnauthorized ||
		!strings.Contains(body, "invalid_credentials") {
		t.Errorf("wrong password: %d %s", status, body)
	}
	status, body := call(t, b, "POST", srv.URL+client.LinkPath, `{"password":"correct horse"}`)
	var me struct {
		Name, Email, Subject string
		IsAdmin              bool
	}
	if _ = json.Unmarshal([]byte(body), &me); status != http.StatusOK || me.Subject != "sub-ana" || me.Name != "Ana" || !me.IsAdmin {
		t.Fatalf("link: %d %s", status, body)
	}
	if status, _ := call(t, b, "GET", srv.URL+"/api/me", ""); status != http.StatusOK {
		t.Errorf("me after linking: %d", status)
	}
	if status, body := call(t, b, "POST", srv.URL+client.LinkPath, `{"password":"correct horse"}`); status != http.StatusBadRequest ||
		!strings.Contains(body, "link_expired") {
		t.Errorf("linked twice: %d %s", status, body)
	}
	if status, _ := call(t, b, "POST", srv.URL+client.LinkPath, `{`); status != http.StatusBadRequest {
		t.Errorf("a bad body: %d", status)
	}
}

// One of the account's passkeys links it as its password does; another account's doesn't.
func TestOIDCLinkPasskey(t *testing.T) {
	srv, a, idp := oidcServer(t, false)
	admin := session(t, do(a, "POST", "/api/auth/setup", `{"setupToken":"setup","email":"ana@b.c","password":"correct horse"}`, "", ""))
	key := passkeystest.New(srv.URL)
	w := do(a, "POST", "/api/passkeys/begin", `{"password":"correct horse"}`, admin, "")
	var p prompt
	_ = json.Unmarshal(w.Body.Bytes(), &p)
	answer, err := key.Create(p.Options)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]any{"ceremony": p.Ceremony, "name": "Phone", "credential": json.RawMessage(answer)})
	if w := do(a, "POST", "/api/passkeys", string(body), admin, ""); w.Code != http.StatusCreated {
		t.Fatalf("add passkey: %d %s", w.Code, w.Body)
	}

	if status, body := call(t, newBrowser(), "POST", srv.URL+client.LinkPath+"/passkey/begin", ""); status != http.StatusBadRequest ||
		!strings.Contains(body, "link_expired") {
		t.Errorf("begin with nothing to link: %d %s", status, body)
	}
	b := linkPending(t, srv.URL, idp)
	link := func(k *passkeystest.Authenticator) (int, string) {
		status, body := call(t, b, "POST", srv.URL+client.LinkPath+"/passkey/begin", "")
		var p prompt
		if _ = json.Unmarshal([]byte(body), &p); status != http.StatusOK {
			t.Fatalf("begin: %d %s", status, body)
		}
		answer, err := k.Get(p.Options)
		if err != nil {
			t.Fatal(err)
		}
		req, _ := json.Marshal(map[string]any{"ceremony": p.Ceremony, "credential": json.RawMessage(answer)})
		return call(t, b, "POST", srv.URL+client.LinkPath+"/passkey", string(req))
	}
	other := passkeystest.New(srv.URL)
	if _, err := other.Create(p.Options); err != nil { // a passkey this app never registered
		t.Fatal(err)
	}
	if status, body := link(other); status != http.StatusUnauthorized || !strings.Contains(body, "passkey_unknown") {
		t.Errorf("an unknown passkey: %d %s", status, body)
	}
	if status, body := link(key); status != http.StatusOK || !strings.Contains(body, `"subject":"sub-ana"`) || sessionOf(b, srv.URL) == "" {
		t.Fatalf("link: %d %s", status, body)
	}
	if status, _ := call(t, b, "POST", srv.URL+client.LinkPath+"/passkey/begin", ""); status != http.StatusBadRequest {
		t.Errorf("begin once linked: %d", status)
	}
}

// Not linking forgets the waiting sign-in: nothing is linked and no one is signed in.
func TestOIDCCancelLink(t *testing.T) {
	srv, a, idp := oidcServer(t, false)
	do(a, "POST", "/api/auth/setup", `{"setupToken":"setup","email":"ana@b.c","password":"correct horse"}`, "", "")
	b := linkPending(t, srv.URL, idp)
	if status, _ := call(t, b, "DELETE", srv.URL+client.LinkPath, ""); status != http.StatusNoContent {
		t.Fatalf("cancel: %d", status)
	}
	if status, _ := call(t, b, "POST", srv.URL+client.LinkPath, `{"password":"correct horse"}`); status != http.StatusBadRequest {
		t.Errorf("link after cancelling: %d", status)
	}
	if sessionOf(b, srv.URL) != "" {
		t.Error("signed in")
	}
}

// Guesses at the password count against the address like failed sign-ins, the same limit: 4 of them and 6 wrong
// passwords at sign-in reach it, below the account's own limit.
func TestOIDCLinkLimited(t *testing.T) {
	srv, a, idp := oidcServer(t, false)
	do(a, "POST", "/api/auth/setup", `{"setupToken":"setup","email":"ana@b.c","password":"correct horse"}`, "", "")
	b := linkPending(t, srv.URL, idp)
	for i := range 10 {
		path, body := client.LinkPath, `{"password":"not my password"}`
		if i >= 4 {
			path, body = "/api/auth/login", `{"email":"someone@b.c","password":"a guess"}`
		}
		if status, _ := call(t, b, "POST", srv.URL+path, body); status != http.StatusUnauthorized {
			t.Fatalf("guess %d: %d", i, status)
		}
	}
	if status, body := call(t, b, "POST", srv.URL+client.LinkPath, `{"password":"correct horse"}`); status != http.StatusTooManyRequests ||
		!strings.Contains(body, "too_many_attempts") {
		t.Errorf("over the limit: %d %s", status, body)
	}
	if status, _ := call(t, newBrowser(), "POST", srv.URL+"/api/auth/login", `{"email":"ana@b.c","password":"correct horse"}`); status != http.StatusTooManyRequests {
		t.Errorf("password sign-in over the limit: %d", status)
	}
}

// Guesses at the password of one account to link count against that account too, from any address: a sign-in at
// the provider with its email, then guesses from many addresses, stop at the account's limit.
func TestOIDCLinkLimitedPerAccount(t *testing.T) {
	srv, a, idp := oidcServer(t, false, func(c *config.Config) {
		c.RealIPHeader, c.TrustedProxies = "X-Real-IP", []netip.Prefix{netip.MustParsePrefix("127.0.0.0/8")}
	})
	do(a, "POST", "/api/auth/setup", `{"setupToken":"setup","email":"ana@b.c","password":"correct horse"}`, "", "")
	b := linkPending(t, srv.URL, idp)
	from := func(ip, password string) (int, string) {
		req, _ := http.NewRequest("POST", srv.URL+client.LinkPath, strings.NewReader(`{"password":"`+password+`"}`))
		req.Header.Set("X-Real-IP", ip)
		res, err := b.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		raw, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(raw)
	}
	for i := range 5 {
		if status, _ := from(fmt.Sprintf("198.51.100.%d", i), "not my password"); status != http.StatusUnauthorized {
			t.Fatalf("guess %d: %d", i, status)
		}
	}
	if status, body := from("198.51.100.99", "correct horse"); status != http.StatusTooManyRequests || !strings.Contains(body, "too_many_attempts") {
		t.Errorf("over the account's limit: %d %s", status, body)
	}
}
