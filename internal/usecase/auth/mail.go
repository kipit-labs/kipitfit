package auth

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

const (
	ResetTTL    = time.Hour
	mailTimeout = 20 * time.Second
)

var (
	ErrMailOff      = domain.Coded(domain.ErrInvalid, "mail_off", "this server sends no email: ask an admin to reset your password")
	ErrInvalidReset = domain.Coded(domain.ErrInvalid, "invalid_reset", "this reset link is invalid, used or expired")
)

// send mails m and reports whether it went; failures are logged: the hoster's SMTP server is down or refuses.
func (s *Service) send(ctx context.Context, m domain.Mail) bool {
	if s.mailer == nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), mailTimeout)
	defer cancel()
	if err := s.mailer.Send(ctx, m); err != nil {
		s.log.Warn("send email", "to", m.To, "err", err)
		return false
	}
	return true
}

// Wait returns once the reset emails on their way are sent, for a clean shutdown.
func (s *Service) Wait() { s.sends.Wait() }

// ForgotPassword mails a reset link to the account with email, if there is one. The answer is the same either way,
// and as fast: the email goes out after it, so no one learns who has an account.
func (s *Service) ForgotPassword(ctx context.Context, email string) error {
	if s.oidc.LocalOff {
		return ErrLocalLoginOff
	}
	if s.mailer == nil {
		return ErrMailOff
	}
	email, err := normalizeEmail(email)
	if err != nil {
		return err
	}
	u, err := s.users.GetUserByEmail(ctx, email)
	if errors.Is(err, domain.ErrNotFound) || err == nil && u.Subject != "" { // the provider's accounts have no password here
		return nil
	}
	if err != nil {
		return err
	}
	token := randomToken(32)
	if err := s.users.CreatePasswordReset(ctx, domain.PasswordReset{TokenHash: hashToken(token), UserID: u.ID, ExpiresAt: time.Now().Add(ResetTTL)}); err != nil {
		return err
	}
	m := resetMail(u, s.appURL+"/reset?token="+url.QueryEscape(token))
	s.sends.Go(func() { s.send(ctx, m) })
	return nil
}

// ResetPassword sets a new password with an emailed link, once. Every session ends: whoever had the old password is
// out. It returns the user and a new session token.
func (s *Service) ResetPassword(ctx context.Context, token, password string) (domain.User, string, error) {
	if s.oidc.LocalOff {
		return domain.User{}, "", ErrLocalLoginOff
	}
	if err := validatePassword(password); err != nil {
		return domain.User{}, "", err
	}
	userID, err := s.users.TakePasswordReset(ctx, hashToken(token))
	if errors.Is(err, domain.ErrNotFound) {
		return domain.User{}, "", ErrInvalidReset
	}
	if err != nil {
		return domain.User{}, "", err
	}
	if u, err := s.users.GetUser(ctx, userID); err != nil {
		return domain.User{}, "", err
	} else if u.Subject != "" {
		return domain.User{}, "", ErrInvalidReset
	}
	hash, err := s.hasher.Hash(password)
	if err != nil {
		return domain.User{}, "", err
	}
	if err := s.users.SetPassword(ctx, userID, hash); err != nil {
		return domain.User{}, "", err
	}
	if err := s.users.DeleteOtherSessions(ctx, userID, ""); err != nil {
		return domain.User{}, "", err
	}
	return s.SignInAs(ctx, userID)
}

// The emails, in English or French.

func inviteMail(from domain.User, to, link string) domain.Mail {
	name := from.Name
	if name == "" {
		name = from.Email
	}
	days := int(InviteTTL.Hours() / 24)
	if from.Language == "fr" {
		return domain.Mail{To: to, Subject: name + " vous invite sur kipitfit", Text: fmt.Sprintf(
			"%s vous invite à vous entraîner ensemble sur kipitfit.\n\nCréez votre compte avec ce lien, valable %d jours :\n%s\n\n"+
				"Si vous ne l'attendiez pas, ignorez cet e-mail.\n", name, days, link)}
	}
	return domain.Mail{To: to, Subject: name + " invites you to kipitfit", Text: fmt.Sprintf(
		"%s invites you to train together on kipitfit.\n\nCreate your account with this link, valid for %d days:\n%s\n\n"+
			"If you weren't expecting it, ignore this email.\n", name, days, link)}
}

func resetMail(u domain.User, link string) domain.Mail {
	if u.Language == "fr" {
		return domain.Mail{To: u.Email, Subject: "Réinitialiser votre mot de passe kipitfit", Text: fmt.Sprintf(
			"%s,\n\nQuelqu'un a demandé à réinitialiser votre mot de passe kipitfit. Choisissez-en un nouveau avec ce lien, "+
				"valable une heure :\n%s\n\nSi ce n'était pas vous, ignorez cet e-mail : votre mot de passe ne change pas.\n", strings.TrimSpace("Bonjour "+u.Name), link)}
	}
	return domain.Mail{To: u.Email, Subject: "Reset your kipitfit password", Text: fmt.Sprintf(
		"%s,\n\nSomeone asked to reset your kipitfit password. Choose a new one with this link, valid for an hour:\n%s\n\n"+
			"If it wasn't you, ignore this email: your password stays the same.\n", strings.TrimSpace("Hello "+u.Name), link)}
}
