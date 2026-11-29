package http

import (
	"errors"
	"net/http"

	"github.com/kipit-labs/kipitfit/internal/usecase/auth"
)

func (a *API) me(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, user(r))
}

func (a *API) updateMe(w http.ResponseWriter, r *http.Request) {
	var p auth.Profile
	if !decode(w, r, &p) {
		return
	}
	u, err := a.auth.UpdateMe(r.Context(), user(r), p)
	if err != nil {
		a.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, u)
}

func (a *API) listInvites(w http.ResponseWriter, r *http.Request) {
	list, err := a.auth.ListInvites(r.Context(), user(r))
	if err != nil {
		a.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (a *API) createInvite(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Email string `json:"email"`
	}
	if !decode(w, r, &b) {
		return
	}
	i, err := a.auth.CreateInvite(r.Context(), user(r), b.Email)
	if err != nil {
		a.fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, i)
}

func (a *API) deleteInvite(w http.ResponseWriter, r *http.Request) {
	if err := a.auth.DeleteInvite(r.Context(), user(r), r.PathValue("id")); err != nil {
		a.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) members(w http.ResponseWriter, r *http.Request) {
	ms, err := a.auth.Members(r.Context(), user(r))
	reply(a, w, http.StatusOK, ms, err)
}

func (a *API) makeAdmin(w http.ResponseWriter, r *http.Request) {
	noContent(a, w, a.auth.MakeAdmin(r.Context(), user(r), r.PathValue("id")))
}

// deleteMe deletes the account; wrong passwords count against the IP like failed sign-ins.
func (a *API) deleteMe(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r)
	if !a.limiter.allow(r.Context(), ip) {
		writeError(w, http.StatusTooManyRequests, "too_many_attempts", "too many attempts, try again later", nil)
		return
	}
	var b struct {
		Password string `json:"password"`
	}
	if !decode(w, r, &b) {
		return
	}
	if err := a.auth.DeleteMe(r.Context(), user(r), b.Password); err != nil {
		if errors.Is(err, auth.ErrWrongPassword) {
			a.limiter.fail(r.Context(), ip)
		}
		a.fail(w, err)
		return
	}
	a.setSessionCookie(w, "", -1)
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) sessions(w http.ResponseWriter, r *http.Request) {
	list, err := a.auth.Sessions(r.Context(), user(r), sessionToken(r))
	reply(a, w, http.StatusOK, list, err)
}

// signOutSession ends one of my sessions; ending this browser's signs it out like logout.
func (a *API) signOutSession(w http.ResponseWriter, r *http.Request) {
	current, err := a.auth.SignOutSession(r.Context(), user(r), r.PathValue("id"), sessionToken(r))
	if err == nil && current {
		a.setSessionCookie(w, "", -1)
	}
	noContent(a, w, err)
}

func (a *API) signOutOthers(w http.ResponseWriter, r *http.Request) {
	noContent(a, w, a.auth.SignOutOthers(r.Context(), user(r), sessionToken(r)))
}
