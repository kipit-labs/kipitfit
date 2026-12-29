package main

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/kipit-labs/kipitid/accounts/accountshttp"
	"github.com/kipit-labs/kipitid/client/clienttest"
	"github.com/kipit-labs/kipitid/social/socialhttp"

	"github.com/kipit-labs/kipitfit/internal/config"
	"github.com/kipit-labs/kipitfit/internal/domain"
	"github.com/kipit-labs/kipitid/accounts/smtp/smtptest"
)

type access int

const (
	public   access = iota
	optional        // anyone; a session, when there is one, shows more
	member          // any signed-in user
	admin
	// agent is MCP: for an agent's token alone, a session is no way in.
	agent
)

// routeAccess is every API route and who may call it: kipitfit's own, and the accounts module's as accountshttp
// declares them (public, or under /api/admin for admins, else members).
var routeAccess = func() map[string]access {
	m := map[string]access{}
	for _, route := range accountsRoutes() {
		_, path := split(route)
		switch {
		case route == accounts.MCPPath:
			m[route] = agent
		case accountshttp.Public(route):
			m[route] = public
		case strings.HasPrefix(path, "/api/admin/"):
			m[route] = admin
		default:
			m[route] = member
		}
	}
	for route, who := range ownRoutes {
		m[route] = who
	}
	return m
}()

// accountsRoutes are the accounts module's routes as kipitfit mounts them connected to a provider: no outside
// providers, its home provider's link step.
func accountsRoutes() []string {
	return accountshttp.Options[domain.User]{ProvidersOff: true, Home: noHome{}, Agents: http.NotFoundHandler(),
		UpdateMe: func(context.Context, domain.User, func(any) error) (domain.User, error) { return domain.User{}, nil }}.Routes()
}

type noHome struct{}

func (noHome) Pending(*http.Request) (accounts.Identity, bool) { return accounts.Identity{}, false }
func (noHome) Claim(*http.Request) (accounts.Identity, func(bool), bool) {
	return accounts.Identity{}, nil, false
}
func (noHome) Drop(http.ResponseWriter, *http.Request) {}

func (noHome) SignOutURL(context.Context, string) (string, error) { return "", nil }

// ownRoutes are kipitfit's own API routes and who may call them.
var ownRoutes = map[string]access{
	"GET /api/health":                                public,
	"GET /api/auth/oidc/start":                       public,
	"GET /api/auth/oidc/callback":                    public,
	"POST /api/kipitid/poke":                         public,
	"GET /api/exercises":                             member,
	"POST /api/exercises":                            member,
	"GET /api/exercises/{id}":                        member,
	"PATCH /api/exercises/{id}":                      member,
	"DELETE /api/exercises/{id}":                     member,
	"GET /api/exercises/{id}/progress":               member,
	"PUT /api/exercises/{id}/step":                   member,
	"GET /api/programs":                              member,
	"POST /api/programs":                             member,
	"PUT /api/programs/{id}":                         member,
	"DELETE /api/programs/{id}":                      member,
	"PUT /api/programs/{id}/active":                  member,
	"DELETE /api/programs/{id}/active":               member,
	"GET /api/routines":                              member,
	"POST /api/routines":                             member,
	"PUT /api/routines/order":                        member,
	"PUT /api/routines/{id}":                         member,
	"DELETE /api/routines/{id}":                      member,
	"GET /api/folders":                               member,
	"POST /api/folders":                              member,
	"PATCH /api/folders/{id}":                        member,
	"DELETE /api/folders/{id}":                       member,
	"GET /api/workouts":                              member,
	"GET /api/workouts/{id}":                         optional,
	"PUT /api/workouts/{id}":                         member,
	"DELETE /api/workouts/{id}":                      member,
	"POST /api/workouts/{id}/routine":                member,
	"PUT /api/workouts/{id}/kudos":                   member,
	"DELETE /api/workouts/{id}/kudos":                member,
	"GET /api/workouts/{id}/comments":                optional,
	"GET /api/workouts/{id}/card.png":                optional,
	"POST /api/workouts/{id}/comments":               member,
	"DELETE /api/workouts/{id}/comments/{commentId}": member,
	"GET /api/feed":                                  member,
	"GET /api/measurements":                          member,
	"POST /api/measurements":                         member,
	"DELETE /api/measurements/{id}":                  member,
	"POST /api/import/preview":                       member,
	"POST /api/import":                               member,
	"GET /api/export.csv":                            member,
	"GET /api/export.json":                           member,
	"GET /api/social/connections":                    member,
	"GET /api/social/people/{id}/picture":            member,
	"GET /api/social/blocks":                         member,
	"PUT /api/social/blocks/{id}":                    member,
	"DELETE /api/social/blocks/{id}":                 member,
	"PUT /api/social/friends/{id}":                   member,
	"DELETE /api/social/friends/{id}":                member,
	"GET /api/push":                                  member,
	"PUT /api/push/subscription":                     member,
	"DELETE /api/push/subscription":                  member,
	"PUT /api/push/rest":                             member,
	"DELETE /api/push/rest":                          member,
	"GET /api/social/people/{id}":                    optional,
	"GET /api/users/{id}/workouts":                   optional,
	"GET /api/stats":                                 member,
	"GET /api/recent":                                member,
	"GET /api/previous":                              member,
	"GET /api/bests":                                 member,
	"GET /api/media/{key...}":                        member,
	"GET /api/library":                               member,
}

// The social module's routes are all listed, so one it adds can't go
// unchecked.
func TestSocialRoutesListed(t *testing.T) {
	for _, route := range append(slices.Clone(socialhttp.Routes), socialhttp.ItemRoutes("/api/workouts/{id}")...) {
		if _, ok := routeAccess[route]; !ok {
			t.Errorf("routeAccess lacks %s", route)
		}
	}
}

// split is a route's method and path; MCP's has none, being any.
func split(route string) (method, path string) {
	if method, path, ok := strings.Cut(route, " "); ok {
		return method, path
	}
	return http.MethodPost, route
}

func path(pattern string) string {
	return strings.NewReplacer("{id}", "01JDZ0000000000000000000ZZ", "{commentId}", "01JDZ0000000000000000000ZY", "{sid}", "01JDZ0000000000000000000ZX", "{key...}", "packs/test/1/x.webp").Replace(pattern)
}

// Signed out, only public and optional routes answer; members are refused admin routes. Connected to kipitid and
// sending email, so their routes are there too.
func TestRoutesRefuseWhoMayNotCallThem(t *testing.T) {
	srv := smtptest.NewServer(t)
	app := newTestAppWith(t, nil, func(c *config.Config) {
		withOIDC(clienttest.NewKipitid(t, "kipitfit", oidcSecret).Provider, false)(c)
		c.SMTPHost, c.SMTPPort, c.SMTPSecurity, c.SMTPFrom = "127.0.0.1", srv.Port, "none", "fit@kipitfit.test"
	})
	adm := app.setUp(t)
	mem := app.join(t, adm, "member@kipitfit.test", "Member")
	anon := app.client(t)
	for route, who := range routeAccess {
		method, pattern := split(route)
		if route == "POST /api/auth/logout" {
			continue // would end the session the other checks use
		}
		t.Run(route, func(t *testing.T) {
			r := anon.do(method, path(pattern), "{}", nil)
			signedOut := r.status == http.StatusUnauthorized && r.code() == "signed_out"
			if signedOut != (who == member || who == admin || who == agent) {
				t.Errorf("signed out: %d %s", r.status, r)
			}
			r = mem.do(method, path(pattern), "{}", nil)
			if refused := r.status == http.StatusForbidden && r.code() == "admin_only"; refused != (who == admin) {
				t.Errorf("member: %d %s", r.status, r)
			}
			if signedOut := r.status == http.StatusUnauthorized && r.code() == "signed_out"; signedOut != (who == agent) {
				t.Errorf("member signed out: %d %s", r.status, r)
			}
		})
	}
}

// A mutation from another site is refused before it reaches any route, even
// with a valid session; reads and the app itself are served with the
// security headers.
func TestCrossSiteAndHeaders(t *testing.T) {
	app := newTestApp(t, nil)
	adm := app.setUp(t)
	req, _ := http.NewRequest("POST", app.url+"/api/admin/invites", strings.NewReader(`{"email":"x@kipitfit.test"}`))
	req.Header.Set("Origin", "https://evil.example")
	res, err := adm.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusForbidden {
		t.Errorf("cross-site invite: %d", res.StatusCode)
	}
	var pending []any
	adm.do("GET", "/api/admin/invites", nil, &pending)
	if len(pending) != 0 {
		t.Errorf("cross-site invite created: %v", pending)
	}

	want(t, "unknown endpoint", adm.do("GET", "/api/nope", nil, nil), http.StatusNotFound, "not_found")
	for _, p := range []string{"/", "/routines/01JDZ0000000000000000000ZZ", "/api/health"} {
		r := adm.do("GET", p, nil, nil)
		if r.status >= 300 || r.header.Get("X-Content-Type-Options") != "nosniff" || r.header.Get("Content-Security-Policy") == "" {
			t.Errorf("%s: %d %v", p, r.status, r.header)
		}
	}
}

// The site's own files, around the home page at "/": the prerendered pages have no address of their own.
func TestSiteFiles(t *testing.T) {
	app := newTestApp(t, nil)
	c := app.client(t)
	c.http.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	for _, p := range []string{"/home.html", "/home.fr.html", "/home.en.open.html"} {
		if r := c.do("GET", p, nil, nil); r.status != http.StatusMovedPermanently || r.header.Get("Location") != "/" {
			t.Errorf("%s: %d to %q, want /", p, r.status, r.header.Get("Location"))
		}
	}
	for p, want := range map[string]string{"/robots.txt": "Sitemap: http://kipitfit.test/sitemap.xml", "/sitemap.xml": "<loc>http://kipitfit.test/</loc>"} {
		if r := c.do("GET", p, nil, nil); r.status != http.StatusOK || !strings.Contains(r.String(), want) {
			t.Errorf("%s: %d %s", p, r.status, r)
		}
	}
	if r := c.do("GET", "/", nil, nil); r.status != http.StatusOK || r.header.Get("Vary") != "Cookie, Accept-Language" {
		t.Errorf("/: %d %v", r.status, r.header)
	}
}
