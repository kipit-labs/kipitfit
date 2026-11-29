package auth

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

// OIDC is signing in at an OpenID Connect provider (kipitid).
type OIDC struct {
	// Provider is its issuer URL: the sign-in page names its host, the account page links there. "" when there is none.
	Provider string
	// LocalOff turns password and passkey sign-in off: the provider is the only way in, so its bans and sign-outs
	// hold here too.
	LocalOff bool
}

var (
	ErrLocalLoginOff = domain.Coded(domain.ErrForbidden, "local_login_off", "sign in with the provider: password sign-in is off here")
	// The email of an account the provider signs in as someone else.
	ErrOIDCEmailTaken   = domain.Coded(domain.ErrConflict, "oidc_email_taken", "an account with this email already exists here")
	ErrOIDCEmailMissing = domain.Coded(domain.ErrInvalid, "oidc_email_missing", "the sign-in provider sent no valid email address")
	ErrReauthRequired   = domain.Coded(domain.ErrForbidden, "reauth_required", "sign in again at the provider first")
	// The provider holds the passkeys of the accounts it made: they sign in there, not here.
	ErrPasskeysAtProvider = domain.Coded(domain.ErrForbidden, "passkeys_at_provider", "manage passkeys at the sign-in provider")
)

// Identity is someone the provider vouched for, from its ID token.
type Identity struct {
	Subject, Email, Name string
	// Admin is what the provider's groups say: it replaces the user's admin rights at every sign-in.
	Admin   bool
	IDToken string
	// AuthTime is when the provider last checked who signs in: zero when it doesn't say.
	AuthTime time.Time
}

// SignInOIDC signs in the user the provider knows as id.Subject, creating them on their first sign-in, and returns
// them with a new session token. A first sign-in with the email of an account made here waits for LinkOIDC
// (ErrLinkRequired): the provider doesn't verify emails, so the email proves nothing.
func (s *Service) SignInOIDC(ctx context.Context, id Identity) (domain.User, string, error) {
	u, err := s.users.GetUserBySubject(ctx, s.oidc.Provider, id.Subject)
	if errors.Is(err, domain.ErrNotFound) {
		u, err = s.createOIDCUser(ctx, id)
	}
	if err != nil {
		return domain.User{}, "", err
	}
	return s.startOIDCSession(ctx, u, id)
}

// startOIDCSession signs u in as the provider said id: its groups decide admin.
func (s *Service) startOIDCSession(ctx context.Context, u domain.User, id Identity) (domain.User, string, error) {
	if u.IsAdmin != id.Admin {
		if err := s.users.SetAdmin(ctx, u.ID, id.Admin); err != nil {
			return domain.User{}, "", err
		}
		u.IsAdmin = id.Admin
	}
	_ = s.users.DeleteExpiredSessions(ctx)
	// No auth time counts as checked now, and one ahead of our clock as now: never fresh for longer.
	authAt := s.now()
	if !id.AuthTime.IsZero() && id.AuthTime.Before(authAt) {
		authAt = id.AuthTime
	}
	token, err := s.startSession(ctx, domain.Session{UserID: u.ID, IDToken: id.IDToken, AuthAt: authAt, Admin: id.Admin})
	return u, token, err
}

// reauthWindow is how long after the provider checked who signed in an account without a password can delete itself.
const reauthWindow = 10 * time.Minute

// checkFresh is the password check of an account without one: the session must come from a sign-in at the provider
// within reauthWindow.
func (s *Service) checkFresh(ctx context.Context, me domain.User, sessionToken string) error {
	sess, err := s.users.GetSession(ctx, hashToken(sessionToken))
	if errors.Is(err, domain.ErrNotFound) {
		return ErrReauthRequired
	}
	if err != nil {
		return err
	}
	if sess.UserID != me.ID || sess.AuthAt.IsZero() || s.now().Sub(sess.AuthAt) > reauthWindow {
		return ErrReauthRequired
	}
	return nil
}

func (s *Service) createOIDCUser(ctx context.Context, id Identity) (domain.User, error) {
	if id.Subject == "" {
		return domain.User{}, ErrOIDCEmailMissing
	}
	email, err := normalizeEmail(id.Email)
	if err != nil {
		return domain.User{}, ErrOIDCEmailMissing
	}
	if other, err := s.users.GetUserByEmail(ctx, email); err == nil && other.Subject == "" {
		return domain.User{}, ErrLinkRequired
	} else if err == nil {
		return domain.User{}, ErrOIDCEmailTaken
	} else if !errors.Is(err, domain.ErrNotFound) {
		return domain.User{}, err
	}
	name := []rune(strings.TrimSpace(id.Name))
	if len(name) > maxNameLength {
		name = name[:maxNameLength]
	}
	u, err := s.users.CreateUser(ctx, domain.User{Email: email, Name: string(name), Issuer: s.oidc.Provider, Subject: id.Subject,
		IsAdmin: id.Admin})
	if errors.Is(err, domain.ErrConflict) {
		// Signed in twice at once (the other made the user), or the email got an account since.
		if u, err := s.users.GetUserBySubject(ctx, s.oidc.Provider, id.Subject); err == nil {
			return u, nil
		}
		return domain.User{}, ErrOIDCEmailTaken
	}
	return u, err
}
