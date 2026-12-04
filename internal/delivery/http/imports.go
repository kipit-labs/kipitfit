package http

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/kipit-labs/kipitfit/internal/domain"
	"github.com/kipit-labs/kipitfit/internal/usecase/imports"
)

const maxImport = 10 << 20

// importFile reads a multipart upload: the export as "file", the unit of its
// unlabelled weights as "unit", its time zone as "tz" (IANA, UTC when none).
func importFile(w http.ResponseWriter, r *http.Request) (imports.File, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, maxImport+1<<20)
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeError(w, http.StatusRequestEntityTooLarge, "file_too_large", "the file is over 10 MB", map[string]any{"max": 10})
		} else {
			writeError(w, http.StatusBadRequest, "invalid_body", "invalid upload: "+err.Error(), nil)
		}
		return imports.File{}, false
	}
	f, _, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_body", "the upload has no file", nil)
		return imports.File{}, false
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxImport+1))
	if err != nil || len(data) > maxImport {
		writeError(w, http.StatusRequestEntityTooLarge, "file_too_large", "the file is over 10 MB", map[string]any{"max": 10})
		return imports.File{}, false
	}
	loc, err := time.LoadLocation(r.FormValue("tz"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_body", "unknown time zone", nil)
		return imports.File{}, false
	}
	return imports.File{Data: data, Unit: domain.Unit(r.FormValue("unit")), Loc: loc}, true
}

func (a *API) previewImport(w http.ResponseWriter, r *http.Request) {
	f, ok := importFile(w, r)
	if !ok {
		return
	}
	p, err := a.imports.Preview(r.Context(), a.user(r), f)
	reply(a, w, http.StatusOK, p, err)
}

// runImport takes the upload of a preview, and "mapping": the names whose
// match was changed, as JSON {name: exercise id, or "" for a new exercise}.
func (a *API) runImport(w http.ResponseWriter, r *http.Request) {
	f, ok := importFile(w, r)
	if !ok {
		return
	}
	var pick map[string]string
	if m := r.FormValue("mapping"); m != "" {
		if err := json.Unmarshal([]byte(m), &pick); err != nil {
			writeError(w, http.StatusBadRequest, "invalid_body", "invalid mapping: "+err.Error(), nil)
			return
		}
	}
	res, err := a.imports.Import(r.Context(), a.user(r), f, pick)
	reply(a, w, http.StatusOK, res, err)
}
