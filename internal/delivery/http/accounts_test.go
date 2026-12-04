package http

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/client/clienttest"

	"github.com/kipit-labs/kipitfit/internal/config"
	"github.com/kipit-labs/kipitfit/internal/domain"
)

// A provider's sign-in with the email of an account made here waits on the link page; the account's password hands
// the account over to it, and the link step is used up.
func TestOIDCLink(t *testing.T) {
	srv, a, idp := oidcServer(t, false)
	do(a, "POST", "/api/auth/setup", `{"setupToken":"setup","email":"admin@b.c","name":"Admin","password":"correct horse"}`, "", "")
	idp.SignIn(&clienttest.User{Subject: "sub-admin", Email: "admin@b.c"})
	b := newBrowser()
	if at := browse(t, b, srv.URL+client.StartPath); at.Path != "/link-account" {
		t.Fatalf("landed on %s", at)
	}
	if status, body := call(t, b, "GET", srv.URL+client.LinkPath, ""); status != http.StatusOK || !strings.Contains(body, `"admin@b.c"`) {
		t.Fatalf("pending: %d %s", status, body)
	}
	if status, body := call(t, b, "POST", srv.URL+client.LinkPath, `{"password":"wrong password"}`); status != http.StatusUnauthorized {
		t.Fatalf("wrong password: %d %s", status, body)
	}
	if status, body := call(t, b, "POST", srv.URL+client.LinkPath, `{"password":"correct horse"}`); status != http.StatusOK {
		t.Fatalf("link: %d %s", status, body)
	}
	if status, body := call(t, b, "GET", srv.URL+"/api/me", ""); status != http.StatusOK || !strings.Contains(body, `"admin@b.c"`) {
		t.Errorf("me: %d %s", status, body)
	}
	if status, _ := call(t, b, "GET", srv.URL+client.LinkPath, ""); status == http.StatusOK {
		t.Error("the link step is still there")
	}
	// Don't link: the waiting sign-in goes.
	idp.SignIn(&clienttest.User{Subject: "sub-other", Email: "admin@b.c"})
	other := newBrowser()
	browse(t, other, srv.URL+client.StartPath)
	if status, body := call(t, other, "DELETE", srv.URL+client.LinkPath, ""); status != http.StatusNoContent {
		t.Errorf("drop: %d %s", status, body)
	}
}

// Connected to kipitid, the state links to kipitid's account page, which links back here.
func TestStateAccountAtKipitid(t *testing.T) {
	_, a, idp := oidcServer(t, false)
	a.kipitid = true
	w := do(a, "GET", "/api/auth/state", "", "", "")
	var st struct{ OIDC, Account string }
	if _ = json.Unmarshal(w.Body.Bytes(), &st); st.OIDC != idp.URL || st.Account != idp.URL+"/account?from=kipitfit" {
		t.Errorf("state = %s", w.Body)
	}
}

// A public workout's route reads the session when there is one; a bad or stale cookie is someone signed out.
func TestOptionalRoutes(t *testing.T) {
	a := newAPI(t)
	if w := do(a, "GET", "/api/users/nobody/workouts", "", "forged", ""); w.Code == http.StatusUnauthorized {
		t.Errorf("a stale cookie on a public route: %d %s", w.Code, w.Body)
	}
	me := member(t, a, "me@b.c", "Me")
	if w := do(a, "GET", "/api/people/not-joined", "", me, ""); w.Code != http.StatusOK {
		t.Errorf("signed in: %d %s", w.Code, w.Body)
	}
}

// Errors answer with their kind's status, the shared modules' kinds as kipitfit's own.
func TestFailStatus(t *testing.T) {
	a := newAPI(t)
	for err, want := range map[error]int{
		accounts.ErrNotAdmin: http.StatusForbidden,
		&domain.Error{Kind: accounts.ErrNotFound, Code: "gone"}: http.StatusNotFound,
		accounts.ErrLastAdmin: http.StatusConflict,
		&domain.Error{Kind: domain.ErrLimited, Code: "too_many_attempts"}:  http.StatusTooManyRequests,
		&domain.Error{Kind: domain.ErrUnavailable, Code: "kipitid_failed"}: http.StatusServiceUnavailable,
		accounts.ErrSignedOut:                            http.StatusUnauthorized,
		fmt.Errorf("bare: %w", accounts.ErrNotFound):     http.StatusNotFound,
		fmt.Errorf("bare: %w", accounts.ErrConflict):     http.StatusConflict,
		fmt.Errorf("bare: %w", accounts.ErrInvalid):      http.StatusBadRequest,
		fmt.Errorf("bare: %w", accounts.ErrUnauthorized): http.StatusUnauthorized,
		errors.New("disk full"):                          http.StatusInternalServerError,
	} {
		w := httptest.NewRecorder()
		a.fail(w, err)
		if w.Code != want {
			t.Errorf("%v: %d, want %d", err, w.Code, want)
		}
	}
}

// The sign-out redirect only replaces the module's 204.
func TestRedirectWriter(t *testing.T) {
	w := httptest.NewRecorder()
	(&redirectWriter{ResponseWriter: w, to: "https://id.example.com/end"}).WriteHeader(http.StatusInternalServerError)
	if w.Code != http.StatusInternalServerError || w.Body.Len() != 0 {
		t.Errorf("a failed sign-out: %d %s", w.Code, w.Body)
	}
}

// Over HTTPS the session cookie is a __Host- one: Secure, on /, no Domain, so a sibling subdomain can't set or shadow
// it (#74). Plain HTTP (dev) keeps the plain name.
func TestHostCookie(t *testing.T) {
	a, _ := newAPIWith(t, func(c *config.Config) { c.CookieSecure = true })
	w := do(a, "POST", "/api/auth/setup", `{"setupToken":"setup","email":"admin@b.c","name":"Admin","password":"correct horse"}`, "", "")
	var found bool
	for _, c := range w.Result().Cookies() {
		if c.Name == "__Host-kipitfit_session" {
			found = c.Secure && c.Path == "/" && c.Domain == "" && c.HttpOnly
		}
	}
	if w.Code != http.StatusCreated || !found {
		t.Errorf("setup over HTTPS = %d %v", w.Code, w.Result().Cookies())
	}
}
