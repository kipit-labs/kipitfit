package http

import (
	"bytes"
	"fmt"
	"html"
	"net/http"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

const workoutPageRoute = "GET /workouts/{id}"

// WorkoutPage serves the web app's index for /workouts/{id}, with the link
// preview tags of a public workout, so chat apps show its card.
func (a *API) WorkoutPage(index []byte) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc(workoutPageRoute, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		id := r.PathValue("id")
		c, err := a.workouts.Card(r.Context(), a.user(r), id)
		if err != nil {
			if !domain.IsKind(err, domain.ErrNotFound) {
				a.log.Error("workout card", "err", err)
			}
			_, _ = w.Write(index)
			return
		}
		url := a.cfg.AppURL + "/workouts/" + id
		var meta bytes.Buffer
		fmt.Fprintf(&meta, "<title>%s · kipitfit</title>\n", html.EscapeString(c.Title))
		for _, m := range [][2]string{
			{"og:type", "article"}, {"og:site_name", "kipitfit"}, {"og:title", c.Title},
			{"og:description", c.Summary}, {"og:url", url},
			{"og:image", a.cfg.AppURL + "/api/workouts/" + id + "/card.png"},
			{"og:image:width", "1200"}, {"og:image:height", "630"},
		} {
			fmt.Fprintf(&meta, "<meta property=%q content=\"%s\" />\n", m[0], html.EscapeString(m[1]))
		}
		fmt.Fprintf(&meta, "<meta name=\"twitter:card\" content=\"summary_large_image\" />\n")
		fmt.Fprintf(&meta, "<meta name=\"description\" content=\"%s\" />\n", html.EscapeString(c.Summary))
		page := bytes.Replace(index, []byte("<title>kipitfit</title>"), nil, 1) // meta has its own title
		if i := bytes.Index(page, []byte("</head>")); i >= 0 {
			page = append(append(page[:i:i], meta.Bytes()...), page[i:]...)
		} else {
			page = append(meta.Bytes(), page...)
		}
		_, _ = w.Write(page)
	})
	return a.acc.Protect(mux) // as HomePage: it records the client a session is read for
}
