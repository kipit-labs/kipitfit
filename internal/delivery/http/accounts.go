package http

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/kipit-labs/kipitid/accounts/accountshttp"
	"github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/social/socialhttp"

	"github.com/kipit-labs/kipitfit/internal/domain"
	"github.com/kipit-labs/kipitfit/internal/usecase/users"
)

// cookieName starts the accounts module's cookies' names.
const cookieName = "kipitfit"

// publicRoutes are kipitfit's own routes reachable without a session, beside the accounts module's.
var publicRoutes = []string{
	homeRoute, // the app signed in, the home page signed out
	"GET /api/health",
	// kipitid's poke says only "pull": anyone may send one (client.PokePath).
	"POST " + client.PokePath,
	"GET " + client.StartPath,
	"GET " + client.CallbackPath, // the browser's sign-in cookie and the provider's code are the credential
}

// optionalRoutes read the session when there is one: signed out, they show what anyone may see (a public workout and
// its comments, a profile).
var optionalRoutes = func() []string {
	m := []string{"GET /api/workouts/{id}", "GET /api/workouts/{id}/card.png", "GET /api/users/{id}/workouts"}
	for _, route := range append(slices.Clone(socialhttp.Routes), socialhttp.ItemRoutes(workoutItem)...) {
		if socialhttp.Public(route) {
			m = append(m, route)
		}
	}
	return m
}()

// mountAccounts serves the accounts module's routes (sign-in, sign-up, account, sessions, passkeys, second factors,
// invites, members, audit) on mux.
func (a *API) mountAccounts(mux *http.ServeMux, s Services) {
	o := accountshttp.Options[domain.User]{Cookie: cookieName, Secure: a.cfg.CookieSecure, Log: a.log,
		WriteError: func(w http.ResponseWriter, _ *http.Request, err error) { a.fail(w, err) },
		State:      a.state,
		UpdateMe: func(ctx context.Context, me domain.User, decode func(any) error) (domain.User, error) {
			var p users.Profile
			if err := decode(&p); err != nil {
				return domain.User{}, err
			}
			return s.Users.UpdateMe(ctx, me, p)
		},
		Public: append(slices.Clone(publicRoutes), optionalRoutes...), LocalOff: a.cfg.LocalLoginOff, MailOff: a.cfg.SMTPHost == "",
		PasskeysOff: s.PasskeysOff, ProvidersOff: true}
	if a.oidc != nil {
		o.Home = home{a}
	}
	a.accounts, a.acc = s.Accounts, accountshttp.Mount(mux, s.Accounts, o)
}

// state adds to the module's the provider people sign in at (its issuer URL: the sign-in page names its host), and,
// connected to kipitid, kipitid's account page, which links back here.
func (a *API) state(_ context.Context, st accounts.State[domain.User]) any {
	out := struct {
		accounts.State[domain.User]
		OIDC    string `json:"oidc,omitempty"`
		Account string `json:"account,omitempty"`
	}{State: st, OIDC: a.cfg.OIDCIssuer}
	if a.kipitid {
		out.Account = strings.TrimSuffix(a.cfg.OIDCIssuer, "/") + "/account?" + url.Values{"from": {a.cfg.OIDCClientID}}.Encode()
	}
	return out
}

// user is the signed-in user, or the zero user signed out: Protect lets the public and optional routes through without
// a session, and those read it here.
func (a *API) user(r *http.Request) domain.User {
	if u, _, ok := a.acc.User(r); ok {
		return u
	}
	u, _, err := a.accounts.Authenticate(r.Context(), a.acc.SessionToken(r))
	if err != nil && !domain.IsKind(err, domain.ErrUnauthorized) {
		a.log.Warn("reading the session of a public route", "err", err) // shown as to someone signed out
	}
	return u
}

// notJoined lists the signed-in user's friends and requests not on kipitfit yet.
func (a *API) notJoined(w http.ResponseWriter, r *http.Request) {
	ids, err := a.users.NotJoined(r.Context(), a.user(r))
	reply(a, w, http.StatusOK, ids, err)
}
