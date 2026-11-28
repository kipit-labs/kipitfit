package http

import (
	"net/http"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

func (a *API) listFriends(w http.ResponseWriter, r *http.Request) {
	c, err := a.social.Connections(r.Context(), user(r))
	reply(a, w, http.StatusOK, c, err)
}

func (a *API) addFriend(w http.ResponseWriter, r *http.Request) {
	rel, err := a.social.AddFriend(r.Context(), user(r), r.PathValue("id"))
	reply(a, w, http.StatusOK, struct {
		Relation domain.Relation `json:"relation"`
	}{rel}, err)
}

func (a *API) removeFriend(w http.ResponseWriter, r *http.Request) {
	noContent(a, w, a.social.RemoveFriend(r.Context(), user(r), r.PathValue("id")))
}

func (a *API) feed(w http.ResponseWriter, r *http.Request) {
	page, err := a.workouts.Feed(r.Context(), user(r), r.URL.Query().Get("after"))
	reply(a, w, http.StatusOK, page, err)
}

func (a *API) profile(w http.ResponseWriter, r *http.Request) {
	p, err := a.social.Profile(r.Context(), user(r), r.PathValue("id"))
	reply(a, w, http.StatusOK, p, err)
}

func (a *API) userWorkouts(w http.ResponseWriter, r *http.Request) {
	page, err := a.workouts.UserWorkouts(r.Context(), user(r), r.PathValue("id"), r.URL.Query().Get("after"))
	reply(a, w, http.StatusOK, page, err)
}
