// Package web embeds the built React SPA (web/dist) into the binary.
package web

import (
	"embed"
	"io/fs"
	"net/http"
	"strings"
)

//go:embed all:dist
var distFS embed.FS

// Files is the built app: index.html, its assets and the home pages.
func Files() fs.FS {
	dist, err := fs.Sub(distFS, "dist")
	if err != nil {
		panic(err)
	}
	return dist
}

// Handler serves static assets and falls back to index.html for SPA routes.
func Handler() http.Handler {
	dist := Files()
	files := http.FileServer(http.FS(dist))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, "/")
		// The home pages are only served at / (internal/delivery/http/home.go).
		if strings.HasPrefix(p, "home.") && strings.HasSuffix(p, ".html") {
			http.Redirect(w, r, "/", http.StatusMovedPermanently)
			return
		}
		if p != "" {
			if _, err := fs.Stat(dist, p); err == nil {
				switch {
				case strings.HasPrefix(p, "assets/"): // Vite hashes these filenames
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				case p == "sw.js", p == "home.js": // a new release's must reach the phone
					w.Header().Set("Cache-Control", "no-cache")
				}
				files.ServeHTTP(w, r)
				return
			}
		}
		w.Header().Set("Cache-Control", "no-cache")
		r2 := r.Clone(r.Context())
		r2.URL.Path = "/"
		files.ServeHTTP(w, r2)
	})
}

// Index is the app's index.html, for pages the server dresses with meta tags.
func Index() []byte {
	b, err := distFS.ReadFile("dist/index.html")
	if err != nil {
		panic(err)
	}
	return b
}
