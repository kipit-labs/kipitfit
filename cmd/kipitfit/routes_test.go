package main

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/kipit-labs/kipitid/client/clienttest"
	"github.com/kipit-labs/kipitid/social/socialhttp"
)

type access int

const (
	public   access = iota
	optional        // anyone; a session, when there is one, shows more
	member          // any signed-in user
	admin
)

// routeAccess is every API route and who may call it.
var routeAccess = map[string]access{
	"GET /api/health":                                public,
	"GET /api/auth/state":                            public,
	"POST /api/auth/setup":                           public,
	"POST /api/auth/login":                           public,
	"POST /api/auth/passkey/begin":                   public,
	"POST /api/auth/passkey/finish":                  public,
	"POST /api/auth/forgot":                          public,
	"POST /api/auth/reset":                           public,
	"POST /api/auth/register":                        public,
	"POST /api/auth/logout":                          public,
	"GET /api/auth/oidc/start":                       public,
	"GET /api/auth/oidc/callback":                    public,
	"GET /api/auth/oidc/link":                        public,
	"POST /api/auth/oidc/link":                       public,
	"DELETE /api/auth/oidc/link":                     public,
	"POST /api/auth/oidc/link/passkey/begin":         public,
	"POST /api/auth/oidc/link/passkey":               public,
	"POST /api/kipitid/poke":                         public,
	"POST /api/invites/accept":                       public,
	"GET /api/me":                                    member,
	"PATCH /api/me":                                  member,
	"DELETE /api/me":                                 member,
	"GET /api/sessions":                              member,
	"DELETE /api/sessions/{id}":                      member,
	"DELETE /api/sessions":                           member,
	"GET /api/passkeys":                              member,
	"POST /api/passkeys/begin":                       member,
	"POST /api/passkeys":                             member,
	"DELETE /api/passkeys/{id}":                      member,
	"GET /api/admin/invites":                         admin,
	"POST /api/admin/invites":                        admin,
	"DELETE /api/admin/invites/{id}":                 admin,
	"GET /api/admin/users":                           admin,
	"PUT /api/admin/users/{id}/admin":                admin,
	"GET /api/exercises":                             member,
	"POST /api/exercises":                            member,
	"GET /api/exercises/{id}":                        member,
	"PATCH /api/exercises/{id}":                      member,
	"DELETE /api/exercises/{id}":                     member,
	"GET /api/exercises/{id}/progress":               member,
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
	"PUT /api/social/friends/{id}":                   member,
	"DELETE /api/social/friends/{id}":                member,
	"GET /api/push":                                  member,
	"PUT /api/push/subscription":                     member,
	"DELETE /api/push/subscription":                  member,
	"PUT /api/push/rest":                             member,
	"DELETE /api/push/rest":                          member,
	"GET /api/social/people/{id}":                    optional,
	"GET /api/people/not-joined":                     member,
	"GET /api/users/{id}/workouts":                   optional,
	"GET /api/stats":                                 member,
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

func path(pattern string) string {
	return strings.NewReplacer("{id}", "01JDZ0000000000000000000ZZ", "{commentId}", "01JDZ0000000000000000000ZY", "{key...}", "packs/test/1/x.webp").Replace(pattern)
}

// Signed out, only public and optional routes answer; members are refused admin routes. Connected to kipitid, so
// its routes are there too.
func TestRoutesRefuseWhoMayNotCallThem(t *testing.T) {
	app := newTestAppWith(t, nil, withOIDC(clienttest.NewKipitid(t, "kipitfit", oidcSecret).Provider, false))
	adm := app.setUp(t)
	mem := app.join(t, adm, "member@kipitfit.test", "Member")
	anon := app.client(t)
	for route, who := range routeAccess {
		method, pattern, _ := strings.Cut(route, " ")
		if route == "POST /api/auth/logout" {
			continue // would end the session the other checks use
		}
		t.Run(route, func(t *testing.T) {
			r := anon.do(method, path(pattern), "{}", nil)
			signedOut := r.status == http.StatusUnauthorized && r.code() == "signed_out"
			if signedOut != (who == member || who == admin) {
				t.Errorf("signed out: %d %s", r.status, r)
			}
			r = mem.do(method, path(pattern), "{}", nil)
			if refused := r.status == http.StatusForbidden && r.code() == "admin_only"; refused != (who == admin) {
				t.Errorf("member: %d %s", r.status, r)
			}
			if who != public && who != optional && r.status == http.StatusUnauthorized {
				t.Errorf("member signed out: %s", r)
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
