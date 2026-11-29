package auth

import (
	"context"
	"errors"
	"strings"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

// OIDC is signing in at an OpenID Connect provider (kipitid).
type OIDC struct {
	// Provider names it on the sign-in page; "" when there is none.
	Provider string
	// LocalOff turns password and passkey sign-in off: the provider is the only way in, so its bans and sign-outs
	// hold here too.
	LocalOff bool
}

var (
	ErrLocalLoginOff = domain.Coded(domain.ErrForbidden, "local_login_off", "sign in with the provider: password sign-in is off here")
	// Emails at kipitid aren't verified: an account made here is never taken over by someone using its email there.
	ErrOIDCEmailTaken   = domain.Coded(domain.ErrConflict, "oidc_email_taken", "an account with this email already exists here")
	ErrOIDCEmailMissing = domain.Coded(domain.ErrInvalid, "oidc_email_missing", "the sign-in provider sent no valid email address")
)

// Identity is someone the provider vouched for, from its ID token.
type Identity struct {
	Subject, Email, Name string
	// Admin is what the provider's groups say: it replaces the user's admin rights at every sign-in.
	Admin   bool
	IDToken string
}

// SignInOIDC signs in the user the provider knows as id.Subject, creating them on their first sign-in, and returns
// them with a new session token. A first sign-in with the email of an account made here is refused: the provider
// doesn't verify emails, so the email proves nothing.
func (s *Service) SignInOIDC(ctx context.Context, id Identity) (domain.User, string, error) {
	u, err := s.users.GetUserBySubject(ctx, id.Subject)
	if errors.Is(err, domain.ErrNotFound) {
		u, err = s.createOIDCUser(ctx, id)
	}
	if err != nil {
		return domain.User{}, "", err
	}
	if u.IsAdmin != id.Admin {
		if err := s.users.SetAdmin(ctx, u.ID, id.Admin); err != nil {
			return domain.User{}, "", err
		}
		u.IsAdmin = id.Admin
	}
	_ = s.users.DeleteExpiredSessions(ctx)
	token, err := s.startSession(ctx, u.ID, id.IDToken)
	return u, token, err
}

func (s *Service) createOIDCUser(ctx context.Context, id Identity) (domain.User, error) {
	if id.Subject == "" {
		return domain.User{}, ErrOIDCEmailMissing
	}
	email, err := normalizeEmail(id.Email)
	if err != nil {
		return domain.User{}, ErrOIDCEmailMissing
	}
	if _, err := s.users.GetUserByEmail(ctx, email); err == nil {
		return domain.User{}, ErrOIDCEmailTaken
	} else if !errors.Is(err, domain.ErrNotFound) {
		return domain.User{}, err
	}
	name := []rune(strings.TrimSpace(id.Name))
	if len(name) > maxNameLength {
		name = name[:maxNameLength]
	}
	u, err := s.users.CreateUser(ctx, domain.User{Email: email, Name: string(name), Subject: id.Subject, IsAdmin: id.Admin})
	if errors.Is(err, domain.ErrConflict) {
		// Signed in twice at once (the other made the user), or the email got an account since.
		if u, err := s.users.GetUserBySubject(ctx, id.Subject); err == nil {
			return u, nil
		}
		return domain.User{}, ErrOIDCEmailTaken
	}
	return u, err
}
