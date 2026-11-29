package http

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/kipit-labs/kipitfit/internal/usecase/auth"
)

// retyped runs a call that takes the password again under the failure limiter: wrong passwords count against the IP
// like failed sign-ins. It reports whether run succeeded; else the answer is written.
func (a *API) retyped(w http.ResponseWriter, r *http.Request, body any, run func() error) bool {
	ip := clientIP(r)
	if !a.limiter.allow(r.Context(), ip) {
		writeError(w, http.StatusTooManyRequests, "too_many_attempts", "too many attempts, try again later", nil)
		return false
	}
	if !decode(w, r, body) {
		return false
	}
	if err := run(); err != nil {
		if errors.Is(err, auth.ErrWrongPassword) {
			a.limiter.fail(r.Context(), ip)
		}
		a.fail(w, err)
		return false
	}
	return true
}

func (a *API) passkeys(w http.ResponseWriter, r *http.Request) {
	list, err := a.auth.Passkeys(r.Context(), user(r))
	reply(a, w, http.StatusOK, list, err)
}

func (a *API) beginPasskey(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Password string `json:"password"`
	}
	var p auth.PasskeyPrompt
	if a.retyped(w, r, &b, func() (err error) {
		p, err = a.auth.BeginPasskey(r.Context(), user(r), b.Password)
		return err
	}) {
		writeJSON(w, http.StatusOK, p)
	}
}

func (a *API) addPasskey(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Ceremony   string          `json:"ceremony"`
		Name       string          `json:"name"`
		Credential json.RawMessage `json:"credential"`
	}
	if !decode(w, r, &b) {
		return
	}
	p, err := a.auth.FinishPasskey(r.Context(), user(r), b.Ceremony, b.Name, b.Credential)
	reply(a, w, http.StatusCreated, p, err)
}

func (a *API) deletePasskey(w http.ResponseWriter, r *http.Request) {
	noContent(a, w, a.auth.DeletePasskey(r.Context(), user(r), r.PathValue("id")))
}

func (a *API) beginPasskeyLogin(w http.ResponseWriter, r *http.Request) {
	p, err := a.auth.BeginPasskeyLogin(r.Context())
	reply(a, w, http.StatusOK, p, err)
}

func (a *API) finishPasskeyLogin(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Ceremony   string          `json:"ceremony"`
		Credential json.RawMessage `json:"credential"`
	}
	a.limited(w, r, &b, func() (any, string, error) {
		return a.auth.FinishPasskeyLogin(r.Context(), b.Ceremony, b.Credential)
	}, http.StatusOK)
}
