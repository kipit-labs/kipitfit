package http

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

// Each member lists their own signed-in browsers and ends one, or all but this one; ending this one clears the cookie.
func TestSessionsAPI(t *testing.T) {
	a := newAPI(t)
	admin, friend := twoSessions(t, a)
	phone := session(t, do(a, "POST", "/api/auth/login", `{"email":"admin@b.c","password":"correct horse"}`, "", ""))

	r := func(cookie string) []struct {
		ID, UserAgent string
		Current       bool
	} {
		w := do(a, "GET", "/api/sessions", "", cookie, "")
		var list []struct {
			ID, UserAgent string
			Current       bool
		}
		if _ = json.Unmarshal(w.Body.Bytes(), &list); w.Code != http.StatusOK {
			t.Fatalf("list: %d %s", w.Code, w.Body)
		}
		return list
	}
	list := r(admin)
	if len(list) != 2 || !list[0].Current || list[1].Current {
		t.Fatalf("admin's sessions = %+v", list)
	}
	if got := r(friend); len(got) != 1 {
		t.Errorf("friend's sessions = %+v", got)
	}
	other := list[1].ID // the phone's, as the admin's browser sees it

	if w := do(a, "DELETE", "/api/sessions/"+other, "", friend, ""); w.Code != http.StatusNoContent {
		t.Errorf("friend ends the admin's: %d", w.Code)
	}
	if w := do(a, "GET", "/api/me", "", phone, ""); w.Code != http.StatusOK {
		t.Errorf("the friend signed the phone out: %d", w.Code)
	}
	if w := do(a, "DELETE", "/api/sessions/"+other, "", admin, ""); w.Code != http.StatusNoContent || w.Header().Get("Set-Cookie") != "" {
		t.Errorf("end another: %d %v", w.Code, w.Header())
	}
	if w := do(a, "GET", "/api/me", "", phone, ""); w.Code != http.StatusUnauthorized {
		t.Errorf("the phone still signed in: %d", w.Code)
	}

	phone = session(t, do(a, "POST", "/api/auth/login", `{"email":"admin@b.c","password":"correct horse"}`, "", ""))
	if w := do(a, "DELETE", "/api/sessions", "", admin, ""); w.Code != http.StatusNoContent {
		t.Fatalf("end the others: %d %s", w.Code, w.Body)
	}
	if w := do(a, "GET", "/api/me", "", phone, ""); w.Code != http.StatusUnauthorized {
		t.Errorf("the phone survived: %d", w.Code)
	}
	if got := r(friend); len(got) != 1 {
		t.Errorf("the friend was signed out: %+v", got)
	}

	this := r(admin)[0].ID
	w := do(a, "DELETE", "/api/sessions/"+this, "", admin, "")
	if w.Code != http.StatusNoContent || !strings.Contains(w.Header().Get("Set-Cookie"), "Max-Age=0") {
		t.Errorf("end this one: %d %v", w.Code, w.Header())
	}
	if w := do(a, "GET", "/api/me", "", admin, ""); w.Code != http.StatusUnauthorized {
		t.Errorf("still signed in: %d", w.Code)
	}
}
