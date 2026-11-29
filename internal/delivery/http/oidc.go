package http

import (
	"errors"
	"net/http"
	"net/url"

	"github.com/kipit-labs/kipitid/client"

	"github.com/kipit-labs/kipitfit/internal/domain"
	"github.com/kipit-labs/kipitfit/internal/usecase/auth"
)

// oidcApp is the API as the client module's App: the provider vouched for someone, the auth use case signs them in.
type oidcApp struct{ a *API }

func newOIDC(a *API) *client.Client {
	return client.New(client.Config{Issuer: a.cfg.OIDCIssuer, ClientID: a.cfg.OIDCClientID, ClientSecret: a.cfg.OIDCClientSecret,
		AppURL: a.cfg.AppURL, SecureCookies: a.cfg.CookieSecure}, oidcApp{a})
}

// oidcCallback is the client's callback under the per-IP failure limiter: each redeemed code counts at the provider
// against the app's own address, so forged callbacks (a sign-in cookie of their own and a bogus code) are stopped
// here before the provider stops answering the app.
func (a *API) oidcCallback(w http.ResponseWriter, r *http.Request) {
	if !a.limiter.allow(r.Context(), clientIP(r)) {
		http.Redirect(w, r, "/?error=too_many_attempts", http.StatusFound)
		return
	}
	a.oidc.Callback(w, r)
}

func (o oidcApp) SignIn(w http.ResponseWriter, r *http.Request, id client.Identity) error {
	_, token, err := o.a.auth.SignInOIDC(r.Context(), auth.Identity{Subject: id.Subject, Email: id.Email, Name: id.Name,
		Admin: id.Admin, IDToken: id.IDToken, AuthTime: id.AuthTime})
	if err == nil {
		o.a.limiter.reset(clientIP(r))
		o.a.setSessionCookie(w, token, int(auth.SessionTTL.Seconds()))
	}
	return err
}

// Failed sends the browser back to the sign-in page, which shows what went wrong (?error=<code>).
func (o oidcApp) Failed(w http.ResponseWriter, r *http.Request, err error) {
	var ce *client.Error
	var de *domain.Error
	code := "internal"
	switch {
	case errors.As(err, &ce):
		code = ce.Code
		o.a.log.Info("OpenID Connect sign-in failed", "err", err)
		if ce == client.ErrRefused || ce == client.ErrExpired { // a code or sign-in cookie that wasn't the browser's
			o.a.limiter.fail(r.Context(), clientIP(r))
		}
	case errors.As(err, &de):
		code = de.Code
	default:
		o.a.log.Error("OpenID Connect sign-in failed", "err", err)
	}
	http.Redirect(w, r, "/?"+url.Values{"error": {code}}.Encode(), http.StatusFound)
}

// signOutURL is where to send the browser once its session ended: the provider, to sign out there too. "" when the
// session wasn't signed in there, or the provider can't be reached (the app's sign-out is then all there is).
func (a *API) signOutURL(r *http.Request, idToken string) string {
	if a.oidc == nil {
		return ""
	}
	u, err := a.oidc.SignOutURL(r.Context(), idToken)
	if err != nil {
		a.log.Warn("sign out at the provider", "err", err)
	}
	return u
}
