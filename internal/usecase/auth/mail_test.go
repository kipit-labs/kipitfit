package auth

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

// An admin's invite is emailed in the admin's language, its link shown either way; a failed send says so.
func TestInviteEmailed(t *testing.T) {
	ctx := context.Background()
	c, _ := newService(t)
	m := c.mailer.(*fakeMailer)
	admin := newAdmin(t, c)
	admin.Language = "fr"
	inv, err := c.CreateInvite(ctx, admin, "bo@b.c")
	if err != nil || !inv.Emailed {
		t.Fatalf("invite = %+v, %v", inv, err)
	}
	if len(m.sent) != 1 || m.sent[0].To != "bo@b.c" || !strings.Contains(m.sent[0].Subject, "Admin vous invite") || !strings.Contains(m.sent[0].Text, inv.Link) {
		t.Errorf("sent = %+v", m.sent)
	}
	m.fail = true
	if inv, err := c.CreateInvite(ctx, admin, "cy@b.c"); err != nil || inv.Emailed || inv.Link == "" {
		t.Errorf("failed send: %+v, %v", inv, err)
	}
	c.mailer = nil
	if inv, err := c.CreateInvite(ctx, admin, "di@b.c"); err != nil || inv.Emailed {
		t.Errorf("no mail: %+v, %v", inv, err)
	}
}

// Forgot password mails a one-hour link to an existing account only, without telling which; the link sets a new
// password once, signs out everywhere and signs in.
func TestPasswordReset(t *testing.T) {
	ctx := context.Background()
	c, users := newService(t)
	m := c.mailer.(*fakeMailer)
	admin := newAdmin(t, c)
	_, old, _ := c.Login(ctx, "admin@example.com", pw)

	if err := c.ForgotPassword(ctx, "not an email"); !errors.Is(err, ErrInvalidEmail) {
		t.Errorf("not an email: %v", err)
	}
	if err := c.ForgotPassword(ctx, "nobody@b.c"); err != nil {
		t.Fatalf("unknown email: %v", err)
	}
	c.Wait()
	if len(m.sent) != 0 {
		t.Fatalf("mailed an unknown address: %+v", m.sent)
	}
	if err := c.ForgotPassword(ctx, " Admin@Example.com"); err != nil {
		t.Fatal(err)
	}
	c.Wait()
	if len(m.sent) != 1 || m.sent[0].To != "admin@example.com" || !strings.Contains(m.sent[0].Text, "https://fit.example/reset?token=") {
		t.Fatalf("sent = %+v", m.sent)
	}
	_, token, _ := strings.Cut(m.sent[0].Text, "token=")
	token = strings.Fields(token)[0]

	if _, _, err := c.ResetPassword(ctx, token, "short"); !errors.Is(err, errPasswordShort) {
		t.Errorf("short password: %v", err)
	}
	u, session, err := c.ResetPassword(ctx, token, "a brand new password")
	if err != nil || u.ID != admin.ID || session == "" {
		t.Fatalf("reset = %+v, %v", u, err)
	}
	if _, err := c.Authenticate(ctx, old, ""); !errors.Is(err, domain.ErrUnauthorized) {
		t.Errorf("the old session survived: %v", err)
	}
	if _, _, err := c.Login(ctx, "admin@example.com", "a brand new password"); err != nil {
		t.Errorf("new password: %v", err)
	}
	if _, _, err := c.ResetPassword(ctx, token, "yet another password"); !errors.Is(err, ErrInvalidReset) {
		t.Errorf("link used twice: %v", err)
	}
	if len(users.resets) != 0 {
		t.Errorf("reset links left: %+v", users.resets)
	}

	c.mailer = nil
	if err := c.ForgotPassword(ctx, "admin@example.com"); !errors.Is(err, ErrMailOff) {
		t.Errorf("no mail: %v", err)
	}
}

// Emails speak the recipient's language (the inviter's for an invite) and greet without a name when there is none.
func TestMailLanguage(t *testing.T) {
	m := resetMail(domain.User{Email: "ana@b.c", Language: "fr"}, "https://fit.example/reset?token=t")
	if m.Subject != "Réinitialiser votre mot de passe kipitfit" || !strings.HasPrefix(m.Text, "Bonjour,\n") {
		t.Errorf("fr reset = %+v", m)
	}
	if m := resetMail(domain.User{Email: "ana@b.c", Name: "Ana"}, "l"); !strings.HasPrefix(m.Text, "Hello Ana,\n") {
		t.Errorf("en reset = %q", m.Text)
	}
	if m := inviteMail(domain.User{Email: "admin@b.c"}, "bo@b.c", "l"); m.Subject != "admin@b.c invites you to kipitfit" || !strings.Contains(m.Text, "valid for 7 days") {
		t.Errorf("invite = %+v", m)
	}
}
