package http

import (
	"net/http"
	"time"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

func (a *API) listMeasurements(w http.ResponseWriter, r *http.Request) {
	list, err := a.measurements.List(r.Context(), a.user(r))
	if list == nil {
		list = []domain.Measurement{}
	}
	reply(a, w, http.StatusOK, list, err)
}

func (a *API) addMeasurement(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Kind       domain.MeasureKind `json:"kind"`
		Value      int                `json:"value"`
		MeasuredAt time.Time          `json:"measuredAt"`
	}
	if !decode(w, r, &b) {
		return
	}
	m, err := a.measurements.Add(r.Context(), a.user(r), b.Kind, b.Value, b.MeasuredAt)
	reply(a, w, http.StatusCreated, m, err)
}

func (a *API) deleteMeasurement(w http.ResponseWriter, r *http.Request) {
	noContent(a, w, a.measurements.Delete(r.Context(), a.user(r), r.PathValue("id")))
}
