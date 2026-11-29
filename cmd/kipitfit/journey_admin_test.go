package main

import (
	"net/http"
	"testing"
)

// The admin makes Bo admin: he then sees the members and invites people himself.
func TestJourneyMakeAdmin(t *testing.T) {
	app := newTestApp(t, nil)
	admin := app.setUp(t)
	bo := app.join(t, admin, "bo@kipitfit.test", "Bo")
	want(t, "Bo can't invite yet", bo.do("POST", "/api/admin/invites", map[string]string{"email": "cy@kipitfit.test"}, nil), http.StatusForbidden, "admin_only")

	var members []struct {
		ID, Name string
		IsAdmin  bool
	}
	want(t, "members", admin.do("GET", "/api/admin/users", nil, &members), http.StatusOK)
	if len(members) != 2 || members[1].Name != "Bo" || members[1].IsAdmin {
		t.Fatalf("members = %+v", members)
	}
	want(t, "make Bo admin", admin.do("PUT", "/api/admin/users/"+members[1].ID+"/admin", nil, nil), http.StatusNoContent)
	var me user
	bo.do("GET", "/api/me", nil, &me)
	if !me.IsAdmin {
		t.Fatal("Bo isn't admin")
	}
	app.join(t, bo, "cy@kipitfit.test", "Cy")
	want(t, "Bo sees three", bo.do("GET", "/api/admin/users", nil, &members), http.StatusOK)
	if len(members) != 3 {
		t.Errorf("members = %+v", members)
	}
}
