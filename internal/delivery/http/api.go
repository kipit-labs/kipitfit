// Package http exposes the use cases over JSON/HTTP.
package http

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/kipit-labs/kipitid/accounts/accountshttp"
	"github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/social"
	"github.com/kipit-labs/kipitid/social/socialhttp"

	"github.com/kipit-labs/kipitfit/internal/config"
	"github.com/kipit-labs/kipitfit/internal/domain"
	"github.com/kipit-labs/kipitfit/internal/usecase/exercises"
	"github.com/kipit-labs/kipitfit/internal/usecase/exports"
	"github.com/kipit-labs/kipitfit/internal/usecase/imports"
	"github.com/kipit-labs/kipitfit/internal/usecase/library"
	"github.com/kipit-labs/kipitfit/internal/usecase/measurements"
	"github.com/kipit-labs/kipitfit/internal/usecase/programs"
	"github.com/kipit-labs/kipitfit/internal/usecase/push"
	"github.com/kipit-labs/kipitfit/internal/usecase/records"
	"github.com/kipit-labs/kipitfit/internal/usecase/routines"
	"github.com/kipit-labs/kipitfit/internal/usecase/users"
	"github.com/kipit-labs/kipitfit/internal/usecase/workouts"
)

// Codes the API itself answers with, next to domain.Codes, accounts.Codes, accountshttp.Codes and social.Codes;
// each needs a translation under errors.<code> in web/src/locales.
var apiCodes = []string{"file_too_large"}

// Services are the use cases the API serves.
type Services struct {
	// Accounts is the accounts module's service; Users kipitfit's own of the accounts.
	Accounts     *accounts.Service[domain.User]
	Users        *users.Service
	Exercises    *exercises.Service
	Exports      *exports.Service
	Imports      *imports.Service
	Library      *library.Service
	Measurements *measurements.Service
	Programs     *programs.Service
	Push         *push.Service
	Records      *records.Service
	Routines     *routines.Service
	// Social is the friends' service: a *social.Service, or connected to kipitid, its client.Friends.
	Social socialhttp.Service
	// Picture is someone's picture at kipitid; nil without it.
	Picture func(ctx context.Context, id, version string) ([]byte, error)
	// Theme is the look to take from kipitid, zero for the app's own: nil when not connected to it.
	Theme func() client.Theme
	// Interactions are the kudos and comments on workouts.
	Interactions *social.Interactions
	Workouts     *workouts.Service
	// MCP serves AI agents their tools, once the accounts module let them in.
	MCP http.Handler
	// Poke is kipitid's poke, when connected to it: nil otherwise.
	Poke http.HandlerFunc
	// Kipitid is whether the provider is kipitid: its account page then links back here.
	Kipitid bool
	// PasskeysOff is whether Accounts has no passkeys (the app URL isn't at a domain name): their routes aren't served.
	PasskeysOff bool
}

// workoutItem is the route kudos and comments hang off.
const workoutItem = "/api/workouts/{id}"

type API struct {
	accounts     *accounts.Service[domain.User]
	acc          *accountshttp.Server[domain.User]
	users        *users.Service
	exercises    *exercises.Service
	exports      *exports.Service
	imports      *imports.Service
	library      *library.Service
	measurements *measurements.Service
	programs     *programs.Service
	push         *push.Service
	records      *records.Service
	routines     *routines.Service
	workouts     *workouts.Service
	cfg          config.Config
	log          *slog.Logger
	limiter      accountshttp.Limiter // forged sign-in callbacks, per network
	oidc         *client.Client       // nil: no provider
	kipitid      bool
	theme        func() client.Theme // nil: not connected to kipitid
	handler      http.Handler
}

func New(s Services, cfg config.Config, log *slog.Logger) *API {
	a := &API{users: s.Users, exercises: s.Exercises, exports: s.Exports, imports: s.Imports, library: s.Library,
		measurements: s.Measurements, programs: s.Programs, push: s.Push, records: s.Records, routines: s.Routines, workouts: s.Workouts, cfg: cfg,
		log: log, limiter: accountshttp.NewLimiter(10, 15*time.Minute), kipitid: s.Kipitid, theme: s.Theme}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	if cfg.OIDCIssuer != "" {
		a.oidc = newOIDC(a)
		mux.HandleFunc("GET "+client.StartPath, a.oidc.Start)
		mux.HandleFunc("GET "+client.CallbackPath, a.oidcCallback)
	}
	if s.Poke != nil {
		mux.HandleFunc("POST "+client.PokePath, s.Poke)
	}
	a.mountAccounts(mux, s)
	mux.HandleFunc("GET /api/exercises", a.listExercises)
	mux.HandleFunc("POST /api/exercises", a.createExercise)
	mux.HandleFunc("GET /api/exercises/{id}", a.getExercise)
	mux.HandleFunc("PATCH /api/exercises/{id}", a.updateExercise)
	mux.HandleFunc("DELETE /api/exercises/{id}", a.deleteExercise)
	mux.HandleFunc("GET /api/exercises/{id}/progress", a.exerciseProgress)
	mux.HandleFunc("PUT /api/exercises/{id}/step", a.setStep)
	mux.HandleFunc("GET /api/routines", a.listRoutines)
	mux.HandleFunc("POST /api/routines", a.createRoutine)
	mux.HandleFunc("PUT /api/routines/order", a.reorder)
	mux.HandleFunc("PUT /api/routines/{id}", a.updateRoutine)
	mux.HandleFunc("DELETE /api/routines/{id}", a.deleteRoutine)
	mux.HandleFunc("GET /api/programs", a.listPrograms)
	mux.HandleFunc("POST /api/programs", a.createProgram)
	mux.HandleFunc("PUT /api/programs/{id}", a.updateProgram)
	mux.HandleFunc("DELETE /api/programs/{id}", a.deleteProgram)
	mux.HandleFunc("PUT /api/programs/{id}/active", a.startProgram)
	mux.HandleFunc("DELETE /api/programs/{id}/active", a.stopProgram)
	mux.HandleFunc("GET /api/folders", a.listFolders)
	mux.HandleFunc("POST /api/folders", a.createFolder)
	mux.HandleFunc("PATCH /api/folders/{id}", a.renameFolder)
	mux.HandleFunc("DELETE /api/folders/{id}", a.deleteFolder)
	mux.HandleFunc("GET /api/workouts", a.listWorkouts)
	mux.HandleFunc("GET /api/workouts/{id}", a.getWorkout)
	mux.HandleFunc("PUT /api/workouts/{id}", a.putWorkout)
	mux.HandleFunc("DELETE /api/workouts/{id}", a.deleteWorkout)
	mux.HandleFunc("POST /api/workouts/{id}/routine", a.routineFromWorkout)
	mux.HandleFunc("GET /api/workouts/{id}/card.png", a.cardPNG)
	mux.HandleFunc("GET /api/feed", a.feed)
	mux.HandleFunc("GET /api/measurements", a.listMeasurements)
	mux.HandleFunc("POST /api/measurements", a.addMeasurement)
	mux.HandleFunc("DELETE /api/measurements/{id}", a.deleteMeasurement)
	mux.HandleFunc("POST /api/import/preview", a.previewImport)
	mux.HandleFunc("POST /api/import", a.runImport)
	mux.HandleFunc("GET /api/export.csv", a.exportCSV)
	mux.HandleFunc("GET /api/export.json", a.exportJSON)
	mux.HandleFunc("GET /api/users/{id}/workouts", a.userWorkouts)
	so := socialhttp.Options{WriteError: func(w http.ResponseWriter, _ *http.Request, err error) { a.fail(w, err) }, CurrentUser: func(r *http.Request) (string, bool) {
		u := a.user(r)
		return u.ID, u.ID != ""
	}, Picture: s.Picture}
	socialhttp.Mount(mux, s.Social, so)
	socialhttp.MountItems(mux, workoutItem, s.Interactions, s.Workouts.Item, so)
	mux.HandleFunc("GET /api/stats", a.stats)
	mux.HandleFunc("GET /api/previous", a.previous)
	mux.HandleFunc("GET /api/recent", a.recent)
	mux.HandleFunc("GET /api/bests", a.bests)
	mux.HandleFunc("GET /api/push", a.pushDevices)
	mux.HandleFunc("PUT /api/push/subscription", a.subscribePush)
	mux.HandleFunc("DELETE /api/push/subscription", a.unsubscribePush)
	mux.HandleFunc("PUT /api/push/rest", a.scheduleRest)
	mux.HandleFunc("DELETE /api/push/rest", a.cancelRest)
	mux.HandleFunc("GET /api/media/{key...}", a.media)
	mux.HandleFunc("GET /api/library", a.libraryInfo)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, accountshttp.CodeNotFound, "no such endpoint", nil)
	})
	a.handler = a.acc.Protect(mux)
	return a
}

func (a *API) ServeHTTP(w http.ResponseWriter, r *http.Request) { a.handler.ServeHTTP(w, r) }

func (a *API) fail(w http.ResponseWriter, err error) {
	var ce *domain.Error
	var se *social.Error
	switch {
	case errors.As(err, &ce):
		writeError(w, status(ce.Kind), ce.Code, ce.Msg, ce.Params)
	case errors.As(err, &se):
		writeError(w, status(se.Kind), se.Code, se.Msg, se.Params)
	case domain.IsKind(err, domain.ErrUnauthorized): // the social rules' own, for a signed-out write
		writeError(w, http.StatusUnauthorized, accounts.ErrSignedOut.Code, accounts.ErrSignedOut.Msg, nil)
	case domain.IsKind(err, domain.ErrInvalid):
		writeError(w, http.StatusBadRequest, accountshttp.CodeInvalid, err.Error(), nil)
	case domain.IsKind(err, domain.ErrNotFound):
		writeError(w, http.StatusNotFound, accountshttp.CodeNotFound, "not found", nil)
	case domain.IsKind(err, domain.ErrConflict):
		writeError(w, http.StatusConflict, accountshttp.CodeConflict, "already exists", nil)
	case errors.As(err, new(*client.Error)), errors.As(err, new(*client.APIError)):
		// kipitid down, or refusing a friend action: try again.
		a.log.Warn("kipitid didn't take a change", "err", err)
		writeError(w, http.StatusServiceUnavailable, domain.ErrKipitid.Code, domain.ErrKipitid.Msg, nil)
	case errors.Is(err, context.Canceled):
		// The client went away (a reload, a closed tab): nobody reads the answer.
		a.log.Debug("request canceled", "err", err)
		w.WriteHeader(499)
	default:
		a.log.Error("request failed", "err", err)
		writeError(w, http.StatusInternalServerError, accountshttp.CodeInternal, "internal error", nil)
	}
}

// status is the HTTP status of a coded error's kind, kipitfit's or a shared module's.
func status(kind error) int {
	switch {
	case domain.IsKind(kind, domain.ErrUnauthorized):
		return http.StatusUnauthorized
	case domain.IsKind(kind, domain.ErrForbidden):
		return http.StatusForbidden
	case domain.IsKind(kind, domain.ErrNotFound):
		return http.StatusNotFound
	case domain.IsKind(kind, domain.ErrConflict):
		return http.StatusConflict
	case domain.IsKind(kind, domain.ErrLimited):
		return http.StatusTooManyRequests
	case domain.IsKind(kind, domain.ErrUnavailable):
		return http.StatusServiceUnavailable
	default:
		return http.StatusBadRequest
	}
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, accountshttp.CodeInvalidBody, "invalid JSON body: "+err.Error(), nil)
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

type apiError struct {
	Error  string         `json:"error"`
	Code   string         `json:"code"`
	Params map[string]any `json:"params,omitempty"`
}

func writeError(w http.ResponseWriter, status int, code, msg string, params map[string]any) {
	writeJSON(w, status, apiError{Error: msg, Code: code, Params: params})
}
