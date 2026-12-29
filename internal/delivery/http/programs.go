package http

import (
	"net/http"

	"github.com/kipit-labs/kipitfit/internal/usecase/programs"
)

func (a *API) listPrograms(w http.ResponseWriter, r *http.Request) {
	ps, err := a.programs.List(r.Context(), a.user(r))
	reply(a, w, http.StatusOK, ps, err)
}

func (a *API) createProgram(w http.ResponseWriter, r *http.Request) {
	var in programs.Input
	if !decode(w, r, &in) {
		return
	}
	p, err := a.programs.Create(r.Context(), a.user(r), in)
	reply(a, w, http.StatusCreated, p, err)
}

func (a *API) updateProgram(w http.ResponseWriter, r *http.Request) {
	var in programs.Input
	if !decode(w, r, &in) {
		return
	}
	p, err := a.programs.Update(r.Context(), a.user(r), r.PathValue("id"), in)
	reply(a, w, http.StatusOK, p, err)
}

func (a *API) deleteProgram(w http.ResponseWriter, r *http.Request) {
	noContent(a, w, a.programs.Delete(r.Context(), a.user(r), r.PathValue("id")))
}

func (a *API) startProgram(w http.ResponseWriter, r *http.Request) {
	noContent(a, w, a.programs.Start(r.Context(), a.user(r), r.PathValue("id")))
}

func (a *API) stopProgram(w http.ResponseWriter, r *http.Request) {
	noContent(a, w, a.programs.Stop(r.Context(), a.user(r), r.PathValue("id")))
}
