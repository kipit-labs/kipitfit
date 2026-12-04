package http

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// download sends body as a file to save, named kipitfit-<date>.<ext>.
func download(w http.ResponseWriter, contentType, ext string, body []byte) {
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="kipitfit-%s.%s"`, time.Now().UTC().Format("2006-01-02"), ext))
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(body)
}

// exportCSV is the workouts as a Hevy CSV, local times in "tz" (IANA, UTC
// when none). Built whole before sending, so an error is still an error.
func (a *API) exportCSV(w http.ResponseWriter, r *http.Request) {
	loc, err := time.LoadLocation(r.URL.Query().Get("tz"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid", "unknown time zone", nil)
		return
	}
	var buf bytes.Buffer
	if err := a.exports.CSV(r.Context(), a.user(r), &buf, loc); err != nil {
		a.fail(w, err)
		return
	}
	download(w, "text/csv; charset=utf-8", "csv", buf.Bytes())
}

func (a *API) exportJSON(w http.ResponseWriter, r *http.Request) {
	d, err := a.exports.JSON(r.Context(), a.user(r))
	if err != nil {
		a.fail(w, err)
		return
	}
	body, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		a.fail(w, err)
		return
	}
	download(w, "application/json", "json", body)
}
