package http

import (
	"net/http"
	"time"

	"github.com/kipit-labs/kipitfit/internal/usecase/push"
)

func (a *API) pushDevices(w http.ResponseWriter, r *http.Request) {
	d, err := a.push.Devices(r.Context(), user(r))
	reply(a, w, http.StatusOK, d, err)
}

func (a *API) subscribePush(w http.ResponseWriter, r *http.Request) {
	var b push.Subscription
	if !decode(w, r, &b) {
		return
	}
	noContent(a, w, a.push.Subscribe(r.Context(), user(r), b))
}

func (a *API) unsubscribePush(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Endpoint string `json:"endpoint"`
	}
	if !decode(w, r, &b) {
		return
	}
	noContent(a, w, a.push.Unsubscribe(r.Context(), user(r), b.Endpoint))
}

func (a *API) scheduleRest(w http.ResponseWriter, r *http.Request) {
	var b struct {
		EndsAt   time.Time `json:"endsAt"`
		Endpoint string    `json:"endpoint"`
	}
	if !decode(w, r, &b) {
		return
	}
	noContent(a, w, a.push.ScheduleRest(r.Context(), user(r), b.EndsAt, b.Endpoint))
}

func (a *API) cancelRest(w http.ResponseWriter, r *http.Request) {
	a.push.CancelRest(user(r))
	w.WriteHeader(http.StatusNoContent)
}
