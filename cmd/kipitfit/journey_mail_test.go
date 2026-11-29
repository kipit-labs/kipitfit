package main

import (
	"io"
	"mime/quotedprintable"
	"net/http"
	"net/mail"
	"strings"
	"testing"

	"github.com/kipit-labs/kipitfit/internal/config"
	"github.com/kipit-labs/kipitfit/internal/infrastructure/smtp/smtptest"
)

// text is the decoded body of a message the SMTP server received.
func text(t *testing.T, m smtptest.Received) (to, subject, body string) {
	t.Helper()
	msg, err := mail.ReadMessage(strings.NewReader(m.Data))
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(quotedprintable.NewReader(msg.Body))
	return msg.Header.Get("To"), msg.Header.Get("Subject"), string(raw)
}

// linkIn is the first URL in an email's text.
func linkIn(t *testing.T, body string) string {
	t.Helper()
	i := strings.Index(body, "http://kipitfit.test/")
	if i < 0 {
		t.Fatalf("no link in %q", body)
	}
	return strings.Fields(body[i:])[0]
}

// With an SMTP server: the admin's invite reaches Bo by email, and Bo, having forgotten his password, resets it from
// the emailed link, which signs his other browser out.
func TestJourneyMail(t *testing.T) {
	srv := smtptest.NewServer(t)
	app := newTestAppWith(t, nil, func(c *config.Config) {
		c.SMTPHost, c.SMTPPort, c.SMTPSecurity, c.SMTPFrom = "127.0.0.1", srv.Port, "none", "kipitfit <fit@kipitfit.test>"
	})
	admin := app.setUp(t)
	var st struct{ Mail bool }
	want(t, "state", app.client(t).do("GET", "/api/auth/state", nil, &st), http.StatusOK)
	if !st.Mail {
		t.Error("mail off with an SMTP server")
	}

	var inv struct {
		Link    string
		Emailed bool
	}
	want(t, "invite", admin.do("POST", "/api/admin/invites", map[string]string{"email": "bo@kipitfit.test"}, &inv), http.StatusCreated)
	to, subject, body := text(t, <-srv.Messages)
	if !inv.Emailed || to != "<bo@kipitfit.test>" || subject != "Admin invites you to kipitfit" || linkIn(t, body) != inv.Link {
		t.Fatalf("invite %+v emailed to %q: %q %q", inv, to, subject, body)
	}
	_, token, _ := strings.Cut(inv.Link, "token=")
	bo := app.client(t)
	want(t, "accept", bo.do("POST", "/api/invites/accept", map[string]string{"token": token, "name": "Bo", "password": password}, nil), http.StatusCreated)

	phone := app.client(t)
	want(t, "forgot", phone.do("POST", "/api/auth/forgot", map[string]string{"email": "bo@kipitfit.test"}, nil), http.StatusNoContent)
	app.wait()
	_, subject, body = text(t, <-srv.Messages)
	reset := linkIn(t, body)
	if subject != "Reset your kipitfit password" || !strings.HasPrefix(reset, "http://kipitfit.test/reset?token=") || !strings.Contains(body, "Hello Bo,") {
		t.Fatalf("reset email: %q %q", subject, body)
	}
	_, token, _ = strings.Cut(reset, "token=")
	want(t, "new password", phone.do("POST", "/api/auth/reset", map[string]string{"token": token, "password": "a brand new password"}, nil), http.StatusOK)
	want(t, "signed in", phone.do("GET", "/api/me", nil, nil), http.StatusOK)
	want(t, "the other browser out", bo.do("GET", "/api/me", nil, nil), http.StatusUnauthorized)
	want(t, "link used", phone.do("POST", "/api/auth/reset", map[string]string{"token": token, "password": "yet another password"}, nil),
		http.StatusBadRequest, "invalid_reset")
}
