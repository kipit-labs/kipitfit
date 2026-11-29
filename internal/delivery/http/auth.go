package http

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/kipit-labs/kipitid/social/socialhttp"

	"github.com/kipit-labs/kipitfit/internal/usecase/auth"
)

const sessionCookie = "kipitfit_session"

// publicRoutes are reachable without a session.
var publicRoutes = map[string]bool{
	"GET /api/health": true,
	// kipitid's poke says only "pull": anyone may send one (client.PokePath).
	"POST /api/kipitid/poke":        true,
	"GET /api/auth/state":           true,
	"POST /api/auth/setup":          true,
	"POST /api/auth/login":          true,
	"POST /api/auth/passkey/begin":  true,
	"POST /api/auth/passkey/finish": true,
	"POST /api/auth/forgot":         true,
	"POST /api/auth/reset":          true,
	"POST /api/auth/logout":         true,
	"GET /api/auth/oidc/start":      true,
	"GET /api/auth/oidc/callback":   true, // the browser's sign-in cookie and the provider's code are the credential
	// The waiting sign-in's cookie, then the account's password or passkey, are the credential.
	"GET /api/auth/oidc/link":                true,
	"POST /api/auth/oidc/link":               true,
	"DELETE /api/auth/oidc/link":             true,
	"POST /api/auth/oidc/link/passkey/begin": true,
	"POST /api/auth/oidc/link/passkey":       true,
	"POST /api/invites/accept":               true, // the invite token is the credential
	"POST /api/auth/register":                true,
}

// optionalRoutes read the session when there is one: signed out, they show
// what anyone may see (a public workout and its comments, a profile).
var optionalRoutes = func() map[string]bool {
	m := map[string]bool{
		"GET /api/workouts/{id}":          true,
		"GET /api/workouts/{id}/card.png": true,
		"GET /api/users/{id}/workouts":    true,
	}
	for _, route := range append(slices.Clone(socialhttp.Routes), socialhttp.ItemRoutes(workoutItem)...) {
		if socialhttp.Public(route) {
			m[route] = true
		}
	}
	return m
}()

// protect refuses cross-origin mutations and requires a session on every
// route but publicRoutes and optionalRoutes.
func (a *API) protect(mux *http.ServeMux) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !sameOrigin(r) {
			writeError(w, http.StatusForbidden, "cross_origin", "cross-origin request refused", nil)
			return
		}
		_, pattern := mux.Handler(r)
		if publicRoutes[pattern] {
			mux.ServeHTTP(w, r)
			return
		}
		u, err := a.auth.Authenticate(r.Context(), sessionToken(r), r.UserAgent())
		if errors.Is(err, auth.ErrSignedOut) && optionalRoutes[pattern] {
			mux.ServeHTTP(w, r) // a zero user: someone signed out
			return
		}
		if err != nil {
			a.fail(w, err)
			return
		}
		mux.ServeHTTP(w, r.WithContext(withUser(r.Context(), u)))
	})
}

// sameOrigin rejects state-changing requests whose Origin doesn't match the
// host. SameSite=Lax cookies already block most CSRF; this closes the rest.
func sameOrigin(r *http.Request) bool {
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return true
	}
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true // non-browser client
	}
	u, err := url.Parse(origin)
	return err == nil && u.Host == r.Host
}

func sessionToken(r *http.Request) string {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return ""
	}
	return c.Value
}

func (a *API) setSessionCookie(w http.ResponseWriter, token string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    token,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   a.cfg.CookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
}

func (a *API) authState(w http.ResponseWriter, r *http.Request) {
	st, err := a.auth.AuthState(r.Context(), sessionToken(r))
	if err != nil {
		a.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

// limited runs a credential check under the per-IP failure limiter: check
// returns the session token to set, and its failures count against the IP.
func (a *API) limited(w http.ResponseWriter, r *http.Request, body any, check func() (any, string, error), status int) {
	ip := clientIP(r)
	if !a.limiter.allow(r.Context(), ip) {
		writeError(w, http.StatusTooManyRequests, "too_many_attempts", "too many attempts, try again later", nil)
		return
	}
	if !decode(w, r, body) {
		return
	}
	v, token, err := check()
	if err != nil {
		a.limiter.fail(r.Context(), ip)
		a.fail(w, err)
		return
	}
	// No reset on success: a good sign-in between guesses would clear the address's failures.
	a.setSessionCookie(w, token, int(auth.SessionTTL.Seconds()))
	writeJSON(w, status, v)
}

func (a *API) setup(w http.ResponseWriter, r *http.Request) {
	var b struct {
		SetupToken string `json:"setupToken"`
		Email      string `json:"email"`
		Name       string `json:"name"`
		Password   string `json:"password"`
	}
	a.limited(w, r, &b, func() (any, string, error) {
		return a.auth.Setup(r.Context(), b.SetupToken, b.Email, b.Name, b.Password)
	}, http.StatusCreated)
}

func (a *API) login(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	a.limited(w, r, &b, func() (any, string, error) {
		return a.auth.Login(r.Context(), b.Email, b.Password)
	}, http.StatusOK)
}

func (a *API) register(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Email    string `json:"email"`
		Name     string `json:"name"`
		Password string `json:"password"`
	}
	a.limited(w, r, &b, func() (any, string, error) {
		return a.auth.Register(r.Context(), b.Email, b.Name, b.Password)
	}, http.StatusCreated)
}

func (a *API) acceptInvite(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Token    string `json:"token"`
		Name     string `json:"name"`
		Password string `json:"password"`
	}
	a.limited(w, r, &b, func() (any, string, error) {
		return a.auth.AcceptInvite(r.Context(), b.Token, b.Name, b.Password)
	}, http.StatusCreated)
}

// logout ends the session; one signed in at the provider answers where to send the browser to sign out there too.
func (a *API) logout(w http.ResponseWriter, r *http.Request) {
	idToken, err := a.auth.Logout(r.Context(), sessionToken(r))
	if err != nil {
		a.fail(w, err)
		return
	}
	a.setSessionCookie(w, "", -1)
	if u := a.signOutURL(r, idToken); u != "" {
		writeJSON(w, http.StatusOK, map[string]string{"redirect": u})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// clientIP is the address failures count against; RealIP already replaced
// RemoteAddr with the client's when a trusted proxy sent the request.
func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// maxTrackedIPs caps how many addresses a limiter remembers: entries only
// expire when their IP comes back, so a caller rotating addresses (IPv6)
// would otherwise grow the map forever.
const maxTrackedIPs = 10_000

// failLimiter blocks an IP after too many failed attempts within a window.
// Attempts still running count too: concurrent requests would otherwise all
// pass the check before any of them fails.
type failLimiter struct {
	mu     sync.Mutex
	max    int
	window time.Duration
	fails  map[string][]time.Time
	busy   map[string]map[context.Context]bool // attempts running, by request
}

func newFailLimiter(maxFails int, window time.Duration) *failLimiter {
	return &failLimiter{max: maxFails, window: window, fails: map[string][]time.Time{}, busy: map[string]map[context.Context]bool{}}
}

// allow reports whether ip may make an attempt, which then counts until it
// fails or ctx (the request's) ends.
func (l *failLimiter) allow(ctx context.Context, ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.recent(ip))+len(l.busy[ip]) >= l.max {
		return false
	}
	if l.busy[ip] == nil {
		l.busy[ip] = map[context.Context]bool{}
	}
	l.busy[ip][ctx] = true
	context.AfterFunc(ctx, func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		l.done(ctx, ip)
	})
	return true
}

// fail records ctx's attempt as failed.
func (l *failLimiter) fail(ctx context.Context, ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.done(ctx, ip)
	if _, ok := l.fails[ip]; !ok && len(l.fails) >= maxTrackedIPs {
		l.evict()
	}
	l.fails[ip] = append(l.recent(ip), time.Now())
}

// done stops counting ctx's attempt as running; callers hold mu.
func (l *failLimiter) done(ctx context.Context, ip string) {
	if delete(l.busy[ip], ctx); len(l.busy[ip]) == 0 {
		delete(l.busy, ip)
	}
}

// evict drops every expired entry, then arbitrary ones if the map is still
// full; callers hold mu.
func (l *failLimiter) evict() {
	for ip := range l.fails {
		l.recent(ip)
	}
	for ip := range l.fails {
		if len(l.fails) < maxTrackedIPs {
			break
		}
		delete(l.fails, ip)
	}
}

// recent drops expired entries; callers hold mu.
func (l *failLimiter) recent(ip string) []time.Time {
	cutoff := time.Now().Add(-l.window)
	ts := l.fails[ip]
	i := 0
	for i < len(ts) && ts[i].Before(cutoff) {
		i++
	}
	ts = ts[i:]
	if len(ts) == 0 {
		delete(l.fails, ip)
	} else {
		l.fails[ip] = ts
	}
	return ts
}

// forgotPassword mails a reset link. Every request counts, per address so no one floods an inbox, and per IP so no
// one mails the whole user list.
func (a *API) forgotPassword(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Email string `json:"email"`
	}
	if !decode(w, r, &b) {
		return
	}
	ip, to := clientIP(r), strings.ToLower(strings.TrimSpace(b.Email))
	if !a.mailIPs.allow(r.Context(), ip) || !a.mailTo.allow(r.Context(), to) {
		writeError(w, http.StatusTooManyRequests, "too_many_attempts", "too many attempts, try again later", nil)
		return
	}
	a.mailIPs.fail(r.Context(), ip)
	a.mailTo.fail(r.Context(), to)
	noContent(a, w, a.auth.ForgotPassword(r.Context(), b.Email))
}

func (a *API) resetPassword(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	a.limited(w, r, &b, func() (any, string, error) {
		return a.auth.ResetPassword(r.Context(), b.Token, b.Password)
	}, http.StatusOK)
}
