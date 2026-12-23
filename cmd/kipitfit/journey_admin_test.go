package main

import (
	"net/http"
	"testing"
	"time"

	"github.com/kipit-labs/kipitfit/internal/config"
	"github.com/kipit-labs/kipitfit/internal/domain"
	"github.com/kipit-labs/kipitfit/internal/ids"
)

// The admin makes Bo admin: he then sees the members and invites people himself.
func TestJourneyMakeAdmin(t *testing.T) {
	app := newTestApp(t, nil)
	admin := app.setUp(t)
	bo := app.join(t, admin, "bo@kipitfit.test", "Bo")
	want(t, "Bo can't invite yet", bo.do("POST", "/api/admin/invites", map[string]string{"email": "cy@kipitfit.test"}, nil), http.StatusForbidden, "admin_only")

	var members []user
	want(t, "members", admin.do("GET", "/api/admin/users", nil, &members), http.StatusOK)
	if len(members) != 2 || members[1].Name != "Bo" || members[1].admin() {
		t.Fatalf("members = %+v", members)
	}
	want(t, "make Bo admin", admin.do("PUT", "/api/admin/users/"+members[1].ID+"/groups/admin", nil, nil), http.StatusNoContent)
	var me user
	bo.do("GET", "/api/me", nil, &me)
	if !me.admin() {
		t.Fatal("Bo isn't admin")
	}
	// An admin's session needs a second factor first.
	want(t, "Bo invites without one", bo.do("POST", "/api/admin/invites", map[string]string{"email": "cy@kipitfit.test"}, nil),
		http.StatusForbidden, "mfa_setup_required")
	secondFactor(t, bo)
	app.join(t, bo, "cy@kipitfit.test", "Cy")
	want(t, "Bo sees three", bo.do("GET", "/api/admin/users", nil, &members), http.StatusOK)
	if len(members) != 3 {
		t.Errorf("members = %+v", members)
	}
}

// With KIPITFIT_ADMIN_MFA=false an admin goes on without a second factor; once they add one it is asked for.
func TestJourneyAdminMFAOptional(t *testing.T) {
	app := newTestAppWith(t, nil, func(c *config.Config) { c.AdminMFAOptional = true })
	admin := app.client(t)
	want(t, "setup", admin.do("POST", "/api/auth/setup",
		map[string]string{"setupToken": setupToken, "email": "admin@kipitfit.test", "name": "Admin", "password": password}, nil), http.StatusCreated)
	want(t, "no second factor", admin.do("GET", "/api/admin/users", nil, nil), http.StatusOK)
	bo := app.join(t, admin, "bo@kipitfit.test", "Bo")
	want(t, "a member", bo.do("GET", "/api/admin/audit", nil, nil), http.StatusForbidden, "admin_only")
	recovery := secondFactor(t, admin)
	want(t, "just passed it", admin.do("GET", "/api/admin/audit", nil, nil), http.StatusOK)

	again := app.client(t)
	want(t, "password alone", again.do("POST", "/api/auth/login", map[string]string{"email": "admin@kipitfit.test", "password": password}, nil), http.StatusAccepted)
	want(t, "not signed in yet", again.do("GET", "/api/admin/users", nil, nil), http.StatusUnauthorized)
	want(t, "the second factor", again.do("POST", "/api/auth/mfa", map[string]string{"code": recovery}, nil), http.StatusOK)
	want(t, "then admin", again.do("GET", "/api/admin/users", nil, nil), http.StatusOK)
}

// Bo leaves: his account and everything of his go, his kudos and comment on Ana's workout too, and his email can be
// invited again. The admin can't leave the others without an admin; once Ana is one, the admin can go.
func TestJourneyDeleteAccount(t *testing.T) {
	app := newTestApp(t, nil)
	admin := app.setUp(t)
	ana := app.join(t, admin, "ana@kipitfit.test", "Ana")
	bo := app.join(t, admin, "bo@kipitfit.test", "Bo")
	var anaMe, boMe user
	ana.do("GET", "/api/me", nil, &anaMe)
	bo.do("GET", "/api/me", nil, &boMe)
	want(t, "Bo asks", bo.do("PUT", "/api/social/friends/"+anaMe.ID, nil, nil), http.StatusOK)
	want(t, "Ana accepts", ana.do("PUT", "/api/social/friends/"+boMe.ID, nil, nil), http.StatusOK)
	squat := libraryExercise(t, ana, "Barbell Squat")
	id := ids.New()
	finish(t, ana, id, "", squat.ID, time.Date(2026, 11, 20, 18, 0, 0, 0, time.UTC), set(100000, 5))
	want(t, "kudos", bo.do("PUT", "/api/workouts/"+id+"/kudos", nil, nil), http.StatusNoContent)
	want(t, "comment", bo.do("POST", "/api/workouts/"+id+"/comments", map[string]string{"body": "Nice"}, nil), http.StatusCreated)
	finish(t, bo, ids.New(), "", squat.ID, time.Date(2026, 11, 21, 18, 0, 0, 0, time.UTC), set(80000, 5))

	want(t, "wrong password", bo.do("DELETE", "/api/me", map[string]string{"password": "not my password"}, nil), http.StatusBadRequest, "wrong_password")
	want(t, "Bo deletes his account", bo.do("DELETE", "/api/me", map[string]string{"password": password}, nil), http.StatusNoContent)
	want(t, "signed out", bo.do("GET", "/api/me", nil, nil), http.StatusUnauthorized)
	want(t, "can't sign back in", bo.do("POST", "/api/auth/login", map[string]string{"email": "bo@kipitfit.test", "password": password}, nil),
		http.StatusUnauthorized)
	var w sharedWorkout
	ana.do("GET", "/api/workouts/"+id, nil, &w)
	if w.Kudos != 0 || w.Comments != 0 {
		t.Errorf("Bo's kudos and comment stayed: %+v", w)
	}
	var conns struct{ Friends []person }
	ana.do("GET", "/api/social/connections", nil, &conns)
	if len(conns.Friends) != 0 {
		t.Errorf("Ana still has %+v", conns.Friends)
	}
	want(t, "his profile", ana.do("GET", "/api/social/people/"+boMe.ID, nil, nil), http.StatusNotFound)
	app.join(t, admin, "bo@kipitfit.test", "Bo again")

	want(t, "the only admin", admin.do("DELETE", "/api/me", map[string]string{"password": password}, nil), http.StatusConflict, "last_admin")
	want(t, "make Ana admin", admin.do("PUT", "/api/admin/users/"+anaMe.ID+"/groups/admin", nil, nil), http.StatusNoContent)
	want(t, "then the admin can go", admin.do("DELETE", "/api/me", map[string]string{"password": password}, nil), http.StatusNoContent)
}

// The admin signs Bo out of his devices, which doesn't keep him out, then deletes his account, his workouts with it;
// not their own, from the members page.
func TestJourneyAdminEndsSessionsAndDeletes(t *testing.T) {
	app := newTestApp(t, nil)
	admin := app.setUp(t)
	bo := app.join(t, admin, "bo@kipitfit.test", "Bo")
	var me, adminMe user
	bo.do("GET", "/api/me", nil, &me)
	admin.do("GET", "/api/me", nil, &adminMe)
	workout := ids.New()
	finish(t, bo, workout, "", libraryExercise(t, bo, "Barbell Squat").ID, time.Date(2026, 11, 21, 18, 0, 0, 0, time.UTC), set(80000, 5))

	var sessions []struct{ ID string }
	want(t, "Bo's devices", admin.do("GET", "/api/admin/users/"+me.ID+"/sessions", nil, &sessions), http.StatusOK)
	if len(sessions) != 1 {
		t.Fatalf("sessions = %+v", sessions)
	}
	want(t, "sign Bo out everywhere", admin.do("DELETE", "/api/admin/users/"+me.ID+"/sessions", nil, nil), http.StatusNoContent)
	want(t, "Bo signed out", bo.do("GET", "/api/me", nil, nil), http.StatusUnauthorized, "signed_out")
	want(t, "Bo signs in again", bo.do("POST", "/api/auth/login", map[string]string{"email": "bo@kipitfit.test", "password": password}, nil),
		http.StatusOK)

	want(t, "the admin's own account", admin.do("DELETE", "/api/admin/users/"+adminMe.ID, nil, nil), http.StatusBadRequest, "self")
	want(t, "delete Bo", admin.do("DELETE", "/api/admin/users/"+me.ID, nil, nil), http.StatusNoContent)
	want(t, "Bo gone", bo.do("GET", "/api/me", nil, nil), http.StatusUnauthorized, "signed_out")
	var members []user
	want(t, "members", admin.do("GET", "/api/admin/users", nil, &members), http.StatusOK)
	if len(members) != 1 {
		t.Errorf("members = %+v", members)
	}
	if _, err := app.st.FindWorkout(t.Context(), workout); !domain.IsKind(err, domain.ErrNotFound) {
		t.Errorf("Bo's workout: %v", err)
	}
}
