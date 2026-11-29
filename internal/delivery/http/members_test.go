package http

import (
	"encoding/json"
	"net/http"
	"strings"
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

// Deleting your account needs your password, signs you out, and leaves the only admin in place while others remain.
func TestDeleteMeAPI(t *testing.T) {
	a := newAPI(t)
	admin, friend := twoSessions(t, a)
	if w := do(a, "DELETE", "/api/me", `{"password":"nope"}`, friend, ""); w.Code != http.StatusBadRequest || code(t, w) != "wrong_password" {
		t.Errorf("wrong password: %d %s", w.Code, w.Body)
	}
	if w := do(a, "DELETE", "/api/me", `{"password":"correct horse"}`, admin, ""); w.Code != http.StatusConflict || code(t, w) != "last_admin" {
		t.Errorf("only admin: %d %s", w.Code, w.Body)
	}
	w := do(a, "DELETE", "/api/me", `{"password":"correct horse"}`, friend, "")
	if w.Code != http.StatusNoContent || !strings.Contains(w.Header().Get("Set-Cookie"), "Max-Age=0") {
		t.Fatalf("delete: %d %v %s", w.Code, w.Header(), w.Body)
	}
	if w := do(a, "GET", "/api/me", "", friend, ""); w.Code != http.StatusUnauthorized {
		t.Errorf("the deleted account's session: %d", w.Code)
	}
	if w := do(a, "DELETE", "/api/me", `{"password":"correct horse"}`, admin, ""); w.Code != http.StatusNoContent {
		t.Errorf("the last account: %d %s", w.Code, w.Body)
	}
}
