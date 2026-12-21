package http

import (
	"bytes"
	"fmt"
	"io/fs"
	"net/http"
	"slices"
	"strings"
)

// homeRoute is the app's front door, in front of the web app's other pages.
const homeRoute = "/{$}"

// langCookie holds the language picked on this device, shared with the web app (web/src/i18n).
const langCookie = "lang"

var languages = []string{"en", "fr"}

// homePage names one prerendered home page (web/scripts/prerender.mjs).
type homePage struct {
	lang string
	open bool // offers to create an account
}

func (h homePage) file() string {
	if h.open {
		return "home." + h.lang + ".open.html"
	}
	return "home." + h.lang + ".html"
}

// HomePage serves "/": the web app to the signed in, the prerendered home page to everyone else, in the language picked
// on this device, else the browser's; /?lang=fr picks one. The app too when it has something to show signed out: the
// first admin's setup, a sign-in waiting for its second step, or one that failed at the provider. And when the web
// app was built without home pages (make ui-stub).
func (a *API) HomePage(dist fs.FS, app http.Handler) http.Handler {
	pages := map[homePage][]byte{}
	for _, lang := range languages {
		for _, open := range []bool{false, true} {
			h := homePage{lang, open}
			if page, err := fs.ReadFile(dist, h.file()); err == nil {
				pages[h] = bytes.ReplaceAll(page, []byte("{{APP_URL}}"), []byte(a.cfg.AppURL))
			}
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc(homeRoute, func(w http.ResponseWriter, r *http.Request) {
		if lang := r.URL.Query().Get("lang"); supported(lang) {
			http.SetCookie(w, &http.Cookie{Name: langCookie, Value: lang, Path: "/", MaxAge: 365 * 24 * 3600,
				Secure: a.cfg.CookieSecure, SameSite: http.SameSiteLaxMode})
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		w.Header().Set("Vary", "Cookie, Accept-Language")
		w.Header().Set("Cache-Control", "no-cache")
		st, err := a.accounts.State(r.Context(), a.acc.SessionToken(r))
		if err != nil {
			a.log.Error("reading the session for the home page", "err", err) // the app says it can't reach the server
		}
		page := pages[homePage{visitorLanguage(r), st.RegistrationOpen}]
		if page == nil || err != nil || st.User != nil || st.SetupRequired || a.awaitsSecondStep(r) || r.URL.Query().Has("external_error") {
			app.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(page)
	})
	// Protect records the client on the request: reading a session refreshes the address it was last used from.
	return a.acc.Protect(mux)
}

// awaitsSecondStep is whether this browser passed the first step of a sign-in: the app shows the second.
func (a *API) awaitsSecondStep(r *http.Request) bool {
	name := cookieName + "_mfa" // accountshttp's
	if a.cfg.CookieSecure {
		name = "__Host-" + name
	}
	c, err := r.Cookie(name)
	return err == nil && len(a.accounts.PendingMethods(r.Context(), c.Value)) > 0
}

func supported(lang string) bool { return slices.Contains(languages, lang) }

// visitorLanguage is the language picked on this device, else the first supported one the browser lists, else English.
func visitorLanguage(r *http.Request) string {
	if c, err := r.Cookie(langCookie); err == nil && supported(c.Value) {
		return c.Value
	}
	// Browsers list languages by preference, so the q-values are not needed.
	for tag := range strings.SplitSeq(r.Header.Get("Accept-Language"), ",") {
		tag, _, _ = strings.Cut(strings.TrimSpace(tag), ";")
		base, _, _ := strings.Cut(tag, "-")
		if base = strings.ToLower(base); supported(base) {
			return base
		}
	}
	return "en"
}

// Robots is /robots.txt.
func (a *API) Robots(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = fmt.Fprintf(w, "User-agent: *\nDisallow: /api/\n\nSitemap: %s/sitemap.xml\n", a.cfg.AppURL)
}

// Sitemap is /sitemap.xml: the home page, the only one for everyone.
func (a *API) Sitemap(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/xml; charset=utf-8")
	_, _ = fmt.Fprintf(w, `<?xml version="1.0" encoding="UTF-8"?>
<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
  <url><loc>%s/</loc></url>
</urlset>
`, a.cfg.AppURL)
}
