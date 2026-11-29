package http

import (
	"encoding/json"
	"net/http"
	"testing"
)

// Only admins list members and make one admin; the new admin then can too.
func TestMembersAPI(t *testing.T) {
	a := newAPI(t)
	admin, friend := twoSessions(t, a)
	if w := do(a, "GET", "/api/admin/users", "", friend, ""); w.Code != http.StatusForbidden || code(t, w) != "admin_only" {
		t.Errorf("member lists: %d %s", w.Code, w.Body)
	}
	w := do(a, "GET", "/api/admin/users", "", admin, "")
	var ms []struct {
		ID, Name, Email string
		IsAdmin         bool
	}
	if _ = json.Unmarshal(w.Body.Bytes(), &ms); w.Code != http.StatusOK || len(ms) != 2 {
		t.Fatalf("list: %d %s", w.Code, w.Body)
	}
	other := ms[0]
	if other.IsAdmin {
		other = ms[1]
	}
	if w := do(a, "PUT", "/api/admin/users/"+other.ID+"/admin", "", friend, ""); w.Code != http.StatusForbidden {
		t.Errorf("member makes himself admin: %d", w.Code)
	}
	if w := do(a, "PUT", "/api/admin/users/nope/admin", "", admin, ""); w.Code != http.StatusNotFound {
		t.Errorf("unknown: %d", w.Code)
	}
	if w := do(a, "PUT", "/api/admin/users/"+other.ID+"/admin", "", admin, ""); w.Code != http.StatusNoContent {
		t.Fatalf("make admin: %d %s", w.Code, w.Body)
	}
	if w := do(a, "GET", "/api/admin/users", "", friend, ""); w.Code != http.StatusOK {
		t.Errorf("new admin lists: %d %s", w.Code, w.Body)
	}
}
