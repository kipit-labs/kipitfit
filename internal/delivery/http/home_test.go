package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/kipit-labs/kipitfit/internal/config"
)

// homeSite is "/" of a server with an account, "ana@example.com"'s, and her session.
func homeSite(t *testing.T, set func(*config.Config)) (a *API, site http.Handler, session string) {
	t.Helper()
	a, _ = newAPIWith(t, set)
	session = member(t, a, "ana@example.com", "Ana")
	return a, siteOf(a), session
}

func siteOf(a *API) http.Handler {
	return a.HomePage(fstest.MapFS{
		"home.en.html":      {Data: []byte(`home en closed <link rel="canonical" href="{{APP_URL}}/">`)},
		"home.fr.html":      {Data: []byte("home fr closed")},
		"home.en.open.html": {Data: []byte("home en open")},
		"home.fr.open.html": {Data: []byte("home fr open")},
	}, app)
}

var app = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("app")) })

func visit(h http.Handler, path string, headers ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest("GET", path, nil)
	for i := 0; i < len(headers); i += 2 {
		r.Header.Add(headers[i], headers[i+1])
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestHomePageSignedOut(t *testing.T) {
	_, site, session := homeSite(t, func(*config.Config) {})
	for name, headers := range map[string][]string{
		"no session":  nil,
		"bad session": {"Cookie", sessionCookie + "=stale"},
	} {
		w := visit(site, "/", headers...)
		if w.Code != http.StatusOK || !strings.HasPrefix(w.Body.String(), "home en closed") || !strings.Contains(w.Body.String(), `href="http://example.com/"`) {
			t.Errorf("%s: %d %s, want the home page", name, w.Code, w.Body)
		}
		if w.Header().Get("Vary") != "Cookie, Accept-Language" || w.Header().Get("Cache-Control") != "no-cache" ||
			w.Header().Get("Content-Type") != "text/html; charset=utf-8" {
			t.Errorf("%s: %v", name, w.Header())
		}
	}
	w := visit(site, "/", "Cookie", sessionCookie+"="+session)
	if w.Body.String() != "app" || w.Header().Get("Vary") != "Cookie, Accept-Language" || w.Header().Get("Cache-Control") != "no-cache" {
		t.Errorf("signed in: %s %v, want the app", w.Body, w.Header())
	}
}

func TestHomePageEndedSession(t *testing.T) {
	a, site, session := homeSite(t, func(*config.Config) {})
	if err := a.accounts.Logout(context.Background(), session); err != nil {
		t.Fatal(err)
	}
	if w := visit(site, "/", "Cookie", sessionCookie+"="+session); !strings.HasPrefix(w.Body.String(), "home") {
		t.Errorf("%s, want the home page", w.Body)
	}
}

// Create an account is offered only when the sign-up form takes new accounts, as the accounts module says.
func TestHomePageRegistration(t *testing.T) {
	_, site, _ := homeSite(t, func(c *config.Config) { c.RegistrationEnabled = true })
	if w := visit(site, "/"); w.Body.String() != "home en open" {
		t.Errorf("registration on: %s", w.Body)
	}
	if w := visit(site, "/", "Accept-Language", "fr"); w.Body.String() != "home fr open" {
		t.Errorf("registration on, in French: %s", w.Body)
	}
	_, site, _ = homeSite(t, func(c *config.Config) {
		c.RegistrationEnabled, c.LocalLoginOff, c.OIDCIssuer = true, true, "http://id.example.com"
	})
	if w := visit(site, "/"); !strings.HasPrefix(w.Body.String(), "home en closed") {
		t.Errorf("the provider the only way in: %s", w.Body)
	}
}

func TestHomePageLanguage(t *testing.T) {
	_, site, _ := homeSite(t, func(*config.Config) {})
	for _, tt := range []struct{ cookie, accept, want string }{
		{"", "", "home en"},
		{"", "fr-FR,fr;q=0.9,en;q=0.8", "home fr"},
		{"", "de-DE, en;q=0.5", "home en"},
		{"en", "fr-FR", "home en"},
		{"fr", "en-US", "home fr"},
		{"xx", "FR", "home fr"},
	} {
		if w := visit(site, "/", "Cookie", "lang="+tt.cookie, "Accept-Language", tt.accept); !strings.HasPrefix(w.Body.String(), tt.want) {
			t.Errorf("cookie %q, Accept-Language %q: %s, want %s", tt.cookie, tt.accept, w.Body, tt.want)
		}
	}
	w := visit(site, "/?lang=fr")
	if c := w.Result().Cookies(); w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/" || len(c) != 1 || c[0].Name != "lang" || c[0].Value != "fr" {
		t.Errorf("picking French: %d %v", w.Code, w.Header())
	}
	if w := visit(site, "/?lang=xx"); !strings.HasPrefix(w.Body.String(), "home en") {
		t.Errorf("an unknown language: %d %s", w.Code, w.Body)
	}
}

// Signed out, the app keeps "/" when it has something to show there.
func TestHomePageLeavesTheApp(t *testing.T) {
	fresh, _ := newAPIWith(t, func(*config.Config) {})
	if w := visit(siteOf(fresh), "/"); w.Body.String() != "app" {
		t.Errorf("no admin yet: %s, want the app's setup", w.Body)
	}
	a, site, _ := homeSite(t, func(*config.Config) {})
	if w := visit(site, "/?external_error=oidc_expired"); w.Body.String() != "app" {
		t.Errorf("a failed sign-in at the provider: %s, want the app", w.Body)
	}
	if w := visit(site, "/", "Cookie", "kipitfit_mfa=forged"); !strings.HasPrefix(w.Body.String(), "home") {
		t.Errorf("no sign-in waiting: %s, want the home page", w.Body)
	}
	if w := visit(a.HomePage(fstest.MapFS{}, app), "/"); w.Body.String() != "app" {
		t.Errorf("no home page built: %s, want the app", w.Body)
	}
}

func TestRobotsAndSitemap(t *testing.T) {
	a := newAPI(t)
	if w := visit(http.HandlerFunc(a.Robots), "/robots.txt"); !strings.Contains(w.Body.String(), "Sitemap: http://example.com/sitemap.xml") {
		t.Errorf("robots: %s", w.Body)
	}
	if w := visit(http.HandlerFunc(a.Sitemap), "/sitemap.xml"); !strings.Contains(w.Body.String(), "<loc>http://example.com/</loc>") {
		t.Errorf("sitemap: %s", w.Body)
	}
}
