package http

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

// mailbox receives what the app emails.
type mailbox chan domain.Mail

func (m mailbox) Send(_ context.Context, mail domain.Mail) error {
	m <- mail
	return nil
}

// Forgot password answers the same for any email, mails a link to a real account, which sets the password once,
// signs in and signs every other session out.
func TestPasswordResetAPI(t *testing.T) {
	box := make(mailbox, 4)
	a, _ := newAPIMailer(t, box)
	admin, _ := twoSessions(t, a)
	if m := <-box; m.To != "friend@b.c" {
		t.Errorf("the invite went to %q", m.To)
	}
	var st struct{ Mail bool }
	if w := do(a, "GET", "/api/auth/state", "", "", ""); json.Unmarshal(w.Body.Bytes(), &st) != nil || !st.Mail {
		t.Errorf("state: %s", w.Body)
	}
	if w := do(a, "POST", "/api/auth/forgot", `{"email":"nobody@b.c"}`, "", ""); w.Code != http.StatusNoContent {
		t.Errorf("unknown email: %d %s", w.Code, w.Body)
	}
	if w := do(a, "POST", "/api/auth/forgot", `{"email":"admin@b.c"}`, "", ""); w.Code != http.StatusNoContent {
		t.Fatalf("forgot: %d %s", w.Code, w.Body)
	}
	m := <-box
	if m.To != "admin@b.c" {
		t.Errorf("mailed %q", m.To) // and not nobody@b.c: the box would hold it first
	}
	_, token, _ := strings.Cut(m.Text, "token=")
	token = strings.Fields(token)[0]

	if w := do(a, "POST", "/api/auth/reset", `{"token":"nope","password":"a brand new password"}`, "", ""); w.Code != http.StatusBadRequest || code(t, w) != "invalid_reset" {
		t.Errorf("bad token: %d %s", w.Code, w.Body)
	}
	w := do(a, "POST", "/api/auth/reset", `{"token":"`+token+`","password":"a brand new password"}`, "", "")
	if w.Code != http.StatusOK {
		t.Fatalf("reset: %d %s", w.Code, w.Body)
	}
	if w := do(a, "GET", "/api/me", "", session(t, w), ""); w.Code != http.StatusOK {
		t.Errorf("signed in after: %d", w.Code)
	}
	if w := do(a, "GET", "/api/me", "", admin, ""); w.Code != http.StatusUnauthorized {
		t.Errorf("the old session: %d", w.Code)
	}
	if w := do(a, "POST", "/api/auth/login", `{"email":"admin@b.c","password":"a brand new password"}`, "", ""); w.Code != http.StatusOK {
		t.Errorf("new password: %d", w.Code)
	}
}

// Without an SMTP server, forgot password says so and invites aren't emailed.
func TestNoMailAPI(t *testing.T) {
	a := newAPI(t)
	admin, _ := twoSessions(t, a)
	if w := do(a, "POST", "/api/auth/forgot", `{"email":"admin@b.c"}`, "", ""); w.Code != http.StatusBadRequest || code(t, w) != "mail_off" {
		t.Errorf("forgot: %d %s", w.Code, w.Body)
	}
	var inv struct{ Emailed bool }
	if w := do(a, "POST", "/api/admin/invites", `{"email":"cy@b.c"}`, admin, ""); json.Unmarshal(w.Body.Bytes(), &inv) != nil || inv.Emailed {
		t.Errorf("invite: %s", w.Body)
	}
}

// Asking for reset emails is capped per address: an inbox can't be flooded.
func TestForgotCapped(t *testing.T) {
	box := make(mailbox, 8)
	a, _ := newAPIMailer(t, box)
	twoSessions(t, a)
	for i := range 3 {
		if w := do(a, "POST", "/api/auth/forgot", `{"email":"admin@b.c"}`, "", ""); w.Code != http.StatusNoContent {
			t.Fatalf("ask %d: %d", i+1, w.Code)
		}
	}
	if w := do(a, "POST", "/api/auth/forgot", `{"email":" Admin@b.c"}`, "", ""); w.Code != http.StatusTooManyRequests {
		t.Errorf("fourth: %d", w.Code)
	}
	if w := do(a, "POST", "/api/auth/forgot", `{"email":"friend@b.c"}`, "", ""); w.Code != http.StatusNoContent {
		t.Errorf("another address: %d", w.Code)
	}
}
