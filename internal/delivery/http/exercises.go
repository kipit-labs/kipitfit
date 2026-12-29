package http

import (
	"net/http"

	"github.com/kipit-labs/kipitfit/internal/usecase/exercises"
)

func (a *API) listExercises(w http.ResponseWriter, r *http.Request) {
	exs, err := a.exercises.ListExercises(r.Context(), a.user(r))
	if err != nil {
		a.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, exs)
}

func (a *API) getExercise(w http.ResponseWriter, r *http.Request) {
	e, err := a.exercises.GetExercise(r.Context(), a.user(r), r.PathValue("id"))
	if err != nil {
		a.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, e)
}

func (a *API) createExercise(w http.ResponseWriter, r *http.Request) {
	var in exercises.ExerciseInput
	if !decode(w, r, &in) {
		return
	}
	e, err := a.exercises.CreateExercise(r.Context(), a.user(r), in)
	if err != nil {
		a.fail(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, e)
}

func (a *API) updateExercise(w http.ResponseWriter, r *http.Request) {
	var in exercises.ExerciseInput
	if !decode(w, r, &in) {
		return
	}
	e, err := a.exercises.UpdateExercise(r.Context(), a.user(r), r.PathValue("id"), in)
	if err != nil {
		a.fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, e)
}

func (a *API) deleteExercise(w http.ResponseWriter, r *http.Request) {
	if err := a.exercises.DeleteExercise(r.Context(), a.user(r), r.PathValue("id")); err != nil {
		a.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) setStep(w http.ResponseWriter, r *http.Request) {
	var in struct {
		StepG *int `json:"stepG"`
	}
	if !decode(w, r, &in) {
		return
	}
	noContent(a, w, a.exercises.SetStep(r.Context(), a.user(r), r.PathValue("id"), in.StepG))
}

func (a *API) exerciseProgress(w http.ResponseWriter, r *http.Request) {
	p, err := a.records.ExerciseProgress(r.Context(), a.user(r), r.PathValue("id"))
	reply(a, w, http.StatusOK, p, err)
}
