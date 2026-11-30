package http

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"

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
	_, token, err := o.a.auth.SignInOIDC(r.Context(), identity(id))
	if errors.Is(err, auth.ErrLinkRequired) { // kept for the link page, in this browser
		o.a.oidc.HoldLink(w, r, id)
	}
	if err == nil {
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
	if errors.Is(err, auth.ErrLinkRequired) {
		http.Redirect(w, r, "/link-account", http.StatusFound)
		return
	}
	http.Redirect(w, r, "/?"+url.Values{"error": {code}}.Encode(), http.StatusFound)
}

func identity(id client.Identity) auth.Identity {
	return auth.Identity{Subject: id.Subject, Email: id.Email, Name: id.Name, Admin: id.Admin, IDToken: id.IDToken, SID: id.SID,
		AuthTime: id.AuthTime}
}

// pendingLink is the email of the provider's sign-in waiting in this browser to be linked to its account here.
func (a *API) pendingLink(w http.ResponseWriter, r *http.Request) {
	id, ok := a.oidc.PendingLink(r)
	if !ok {
		a.fail(w, auth.ErrLinkExpired)
		return
	}
	// passkeys: whether a passkey can link the account, with local login off too (unlike the state's).
	writeJSON(w, http.StatusOK, map[string]any{"email": strings.ToLower(strings.TrimSpace(id.Email)), "passkeys": a.auth.PasskeysOn()})
}

// linkAccount links the waiting sign-in to the account with its email, once its password proves it is the person's.
func (a *API) linkAccount(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Password string `json:"password"`
	}
	a.linked(w, r, &b, func(id auth.Identity) (domain.User, string, error) {
		return a.auth.LinkOIDC(r.Context(), id, b.Password)
	})
}

// beginPasskeyLink starts the passkey prompt that links the waiting sign-in instead of the password.
func (a *API) beginPasskeyLink(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.oidc.PendingLink(r); !ok {
		a.fail(w, auth.ErrLinkExpired)
		return
	}
	p, err := a.auth.BeginPasskeyLink(r.Context())
	reply(a, w, http.StatusOK, p, err)
}

func (a *API) passkeyLink(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Ceremony   string          `json:"ceremony"`
		Credential json.RawMessage `json:"credential"`
	}
	a.linked(w, r, &b, func(id auth.Identity) (domain.User, string, error) {
		return a.auth.LinkOIDCPasskey(r.Context(), id, b.Ceremony, b.Credential)
	})
}

// linked runs a link of the waiting sign-in under the failure limiter, one request at a time: a wrong password or
// passkey keeps the sign-in waiting, anything else uses it up.
// Wrong answers also count against the held email's account, from any address, like mailTo for reset emails.
func (a *API) linked(w http.ResponseWriter, r *http.Request, body any, link func(auth.Identity) (domain.User, string, error)) {
	held, _ := a.oidc.PendingLink(r)
	account := strings.ToLower(strings.TrimSpace(held.Email))
	if account != "" && !a.linkTo.allow(r.Context(), account) {
		writeError(w, http.StatusTooManyRequests, "too_many_attempts", "too many attempts, try again later", nil)
		return
	}
	a.limited(w, r, body, func() (any, string, error) {
		id, release, ok := a.oidc.ClaimLink(r)
		if !ok {
			return nil, "", auth.ErrLinkExpired
		}
		u, token, err := link(identity(id))
		if errors.Is(err, auth.ErrWrongCredentials) || errors.Is(err, auth.ErrPasskeyUnknown) {
			a.linkTo.fail(r.Context(), account)
		}
		release(err == nil || errors.Is(err, auth.ErrLinkExpired))
		if err == nil {
			a.oidc.DropLink(w, r)
		}
		return u, token, err
	}, http.StatusOK)
}

// cancelLink forgets the waiting sign-in: "don't link".
func (a *API) cancelLink(w http.ResponseWriter, r *http.Request) {
	a.oidc.DropLink(w, r)
	w.WriteHeader(http.StatusNoContent)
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
