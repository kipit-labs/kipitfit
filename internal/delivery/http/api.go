// Package http exposes the use cases over JSON/HTTP.
package http

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/social"
	"github.com/kipit-labs/kipitid/social/socialhttp"

	"github.com/kipit-labs/kipitfit/internal/config"
	"github.com/kipit-labs/kipitfit/internal/domain"
	"github.com/kipit-labs/kipitfit/internal/usecase/auth"
	"github.com/kipit-labs/kipitfit/internal/usecase/exercises"
	"github.com/kipit-labs/kipitfit/internal/usecase/exports"
	"github.com/kipit-labs/kipitfit/internal/usecase/imports"
	"github.com/kipit-labs/kipitfit/internal/usecase/library"
	"github.com/kipit-labs/kipitfit/internal/usecase/measurements"
	"github.com/kipit-labs/kipitfit/internal/usecase/push"
	"github.com/kipit-labs/kipitfit/internal/usecase/records"
	"github.com/kipit-labs/kipitfit/internal/usecase/routines"
	"github.com/kipit-labs/kipitfit/internal/usecase/workouts"
)

// Codes the API itself answers with, next to domain.Codes and social.Codes;
// each needs a translation under errors.<code> in web/src/locales.
var apiCodes = []string{"cross_origin", "too_many_attempts", "invalid_body", "not_found", "conflict", "invalid", "internal", "file_too_large"}

// Services are the use cases the API serves.
type Services struct {
	Auth         *auth.Service
	Exercises    *exercises.Service
	Exports      *exports.Service
	Imports      *imports.Service
	Library      *library.Service
	Measurements *measurements.Service
	Push         *push.Service
	Records      *records.Service
	Routines     *routines.Service
	// Social is the friends' service: a *social.Service, or connected to kipitid, its client.Friends.
	Social socialhttp.Service
	// Interactions are the kudos and comments on workouts.
	Interactions *social.Interactions
	Workouts     *workouts.Service
	// Poke is kipitid's poke, when connected to it: nil otherwise.
	Poke http.HandlerFunc
}

// workoutItem is the route kudos and comments hang off.
const workoutItem = "/api/workouts/{id}"

type API struct {
	auth         *auth.Service
	exercises    *exercises.Service
	exports      *exports.Service
	imports      *imports.Service
	library      *library.Service
	measurements *measurements.Service
	push         *push.Service
	records      *records.Service
	routines     *routines.Service
	workouts     *workouts.Service
	cfg          config.Config
	log          *slog.Logger
	limiter      *failLimiter
	mailIPs      *failLimiter   // reset emails asked for, per IP
	mailTo       *failLimiter   // and per address
	linkTo       *failLimiter   // wrong answers at the link step, per account (the held email)
	oidc         *client.Client // nil: no provider
	handler      http.Handler
}

func New(s Services, cfg config.Config, log *slog.Logger) *API {
	a := &API{auth: s.Auth, exercises: s.Exercises, exports: s.Exports, imports: s.Imports, library: s.Library, measurements: s.Measurements, push: s.Push, records: s.Records, routines: s.Routines,
		workouts: s.Workouts, cfg: cfg, log: log, limiter: newFailLimiter(10, 15*time.Minute),
		mailIPs: newFailLimiter(30, time.Hour), mailTo: newFailLimiter(3, time.Hour), linkTo: newFailLimiter(5, 15*time.Minute)}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	mux.HandleFunc("GET /api/auth/state", a.authState)
	mux.HandleFunc("POST /api/auth/setup", a.setup)
	mux.HandleFunc("POST /api/auth/login", a.login)
	mux.HandleFunc("POST /api/auth/passkey/begin", a.beginPasskeyLogin)
	mux.HandleFunc("POST /api/auth/passkey/finish", a.finishPasskeyLogin)
	mux.HandleFunc("POST /api/auth/forgot", a.forgotPassword)
	mux.HandleFunc("POST /api/auth/reset", a.resetPassword)
	mux.HandleFunc("POST /api/auth/register", a.register)
	mux.HandleFunc("POST /api/auth/logout", a.logout)
	if cfg.OIDCIssuer != "" {
		a.oidc = newOIDC(a)
		mux.HandleFunc("GET "+client.StartPath, a.oidc.Start)
		mux.HandleFunc("GET "+client.CallbackPath, a.oidcCallback)
		mux.HandleFunc("GET "+client.LinkPath, a.pendingLink)
		mux.HandleFunc("POST "+client.LinkPath, a.linkAccount)
		mux.HandleFunc("DELETE "+client.LinkPath, a.cancelLink)
		mux.HandleFunc("POST "+client.LinkPath+"/passkey/begin", a.beginPasskeyLink)
		mux.HandleFunc("POST "+client.LinkPath+"/passkey", a.passkeyLink)
	}
	if s.Poke != nil {
		mux.HandleFunc("POST "+client.PokePath, s.Poke)
	}
	mux.HandleFunc("POST /api/invites/accept", a.acceptInvite)
	mux.HandleFunc("GET /api/me", a.me)
	mux.HandleFunc("PATCH /api/me", a.updateMe)
	mux.HandleFunc("DELETE /api/me", a.deleteMe)
	mux.HandleFunc("GET /api/sessions", a.sessions)
	mux.HandleFunc("DELETE /api/sessions/{id}", a.signOutSession)
	mux.HandleFunc("DELETE /api/sessions", a.signOutOthers)
	mux.HandleFunc("GET /api/passkeys", a.passkeys)
	mux.HandleFunc("POST /api/passkeys/begin", a.beginPasskey)
	mux.HandleFunc("POST /api/passkeys", a.addPasskey)
	mux.HandleFunc("DELETE /api/passkeys/{id}", a.deletePasskey)
	mux.HandleFunc("GET /api/admin/invites", a.listInvites)
	mux.HandleFunc("POST /api/admin/invites", a.createInvite)
	mux.HandleFunc("DELETE /api/admin/invites/{id}", a.deleteInvite)
	mux.HandleFunc("GET /api/admin/users", a.members)
	mux.HandleFunc("PUT /api/admin/users/{id}/admin", a.makeAdmin)
	mux.HandleFunc("GET /api/exercises", a.listExercises)
	mux.HandleFunc("POST /api/exercises", a.createExercise)
	mux.HandleFunc("GET /api/exercises/{id}", a.getExercise)
	mux.HandleFunc("PATCH /api/exercises/{id}", a.updateExercise)
	mux.HandleFunc("DELETE /api/exercises/{id}", a.deleteExercise)
	mux.HandleFunc("GET /api/exercises/{id}/progress", a.exerciseProgress)
	mux.HandleFunc("GET /api/routines", a.listRoutines)
	mux.HandleFunc("POST /api/routines", a.createRoutine)
	mux.HandleFunc("PUT /api/routines/order", a.reorder)
	mux.HandleFunc("PUT /api/routines/{id}", a.updateRoutine)
	mux.HandleFunc("DELETE /api/routines/{id}", a.deleteRoutine)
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
		u := user(r)
		return u.ID, u.ID != ""
	}}
	socialhttp.Mount(mux, s.Social, so)
	mux.HandleFunc("GET /api/people/not-joined", a.notJoined)
	socialhttp.MountItems(mux, workoutItem, s.Interactions, s.Workouts.Item, so)
	mux.HandleFunc("GET /api/stats", a.stats)
	mux.HandleFunc("GET /api/previous", a.previous)
	mux.HandleFunc("GET /api/bests", a.bests)
	mux.HandleFunc("GET /api/push", a.pushDevices)
	mux.HandleFunc("PUT /api/push/subscription", a.subscribePush)
	mux.HandleFunc("DELETE /api/push/subscription", a.unsubscribePush)
	mux.HandleFunc("PUT /api/push/rest", a.scheduleRest)
	mux.HandleFunc("DELETE /api/push/rest", a.cancelRest)
	mux.HandleFunc("GET /api/media/{key...}", a.media)
	mux.HandleFunc("GET /api/library", a.libraryInfo)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		writeError(w, http.StatusNotFound, "not_found", "no such endpoint", nil)
	})
	a.handler = a.protect(mux)
	return a
}

func (a *API) ServeHTTP(w http.ResponseWriter, r *http.Request) { a.handler.ServeHTTP(w, r) }

type userKey struct{}

// user is the signed-in user protect put on the request.
func user(r *http.Request) domain.User {
	u, _ := r.Context().Value(userKey{}).(domain.User)
	return u
}

func withUser(ctx context.Context, u domain.User) context.Context {
	return context.WithValue(ctx, userKey{}, u)
}

func (a *API) fail(w http.ResponseWriter, err error) {
	var ce *domain.Error
	var se *social.Error
	switch {
	case errors.As(err, &ce):
		writeError(w, status(ce.Kind), ce.Code, ce.Msg, ce.Params)
	case errors.As(err, &se):
		writeError(w, status(se.Kind), se.Code, se.Msg, se.Params)
	case errors.Is(err, domain.ErrUnauthorized): // the social rules' own, for a signed-out write
		writeError(w, http.StatusUnauthorized, auth.ErrSignedOut.Code, auth.ErrSignedOut.Msg, nil)
	case errors.Is(err, domain.ErrInvalid):
		writeError(w, http.StatusBadRequest, "invalid", err.Error(), nil)
	case errors.Is(err, domain.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "not found", nil)
	case errors.Is(err, domain.ErrConflict):
		writeError(w, http.StatusConflict, "conflict", "already exists", nil)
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
		writeError(w, http.StatusInternalServerError, "internal", "internal error", nil)
	}
}

func status(kind error) int {
	switch {
	case errors.Is(kind, domain.ErrUnauthorized):
		return http.StatusUnauthorized
	case errors.Is(kind, domain.ErrForbidden):
		return http.StatusForbidden
	case errors.Is(kind, domain.ErrConflict):
		return http.StatusConflict
	case errors.Is(kind, domain.ErrUnavailable):
		return http.StatusServiceUnavailable
	default:
		return http.StatusBadRequest
	}
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_body", "invalid JSON body: "+err.Error(), nil)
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
