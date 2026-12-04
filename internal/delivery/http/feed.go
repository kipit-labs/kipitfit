package http

import "net/http"

func (a *API) feed(w http.ResponseWriter, r *http.Request) {
	page, err := a.workouts.Feed(r.Context(), a.user(r), r.URL.Query().Get("after"))
	reply(a, w, http.StatusOK, page, err)
}

func (a *API) userWorkouts(w http.ResponseWriter, r *http.Request) {
	page, err := a.workouts.UserWorkouts(r.Context(), a.user(r), r.PathValue("id"), r.URL.Query().Get("after"))
	reply(a, w, http.StatusOK, page, err)
}
