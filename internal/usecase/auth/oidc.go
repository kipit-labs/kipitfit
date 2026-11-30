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
	// ClientID is kipitfit's client at the provider: kipitid's account page, opened from here, links back to it.
	ClientID string
	// LocalOff turns password and passkey sign-in off: the provider is the only way in, so its bans and sign-outs
	// hold here too.
	LocalOff bool
	// Kipitid is the provider when it is kipitid: profiles and friendships are its, and the link step hands it the
	// account's friendships. Nil otherwise.
	Kipitid domain.Kipitid
}

var (
	ErrLocalLoginOff = domain.Coded(domain.ErrForbidden, "local_login_off", "sign in with the provider: password sign-in is off here")
	// The email of an account the provider signs in as someone else.
	ErrOIDCEmailTaken   = domain.Coded(domain.ErrConflict, "oidc_email_taken", "an account with this email already exists here")
	ErrOIDCEmailMissing = domain.Coded(domain.ErrInvalid, "oidc_email_missing", "the sign-in provider sent no valid email address")
	ErrReauthRequired   = domain.Coded(domain.ErrForbidden, "reauth_required", "sign in again at the provider first")
	// A sign-in the provider made before it signed the user out everywhere, or while it bans them.
	ErrSignInRevoked = domain.Coded(domain.ErrUnauthorized, "sign_in_revoked", "this sign-in was ended at the provider: sign in again")
	// The provider holds the passkeys of the accounts it made: they sign in there, not here.
	ErrPasskeysAtProvider = domain.Coded(domain.ErrForbidden, "passkeys_at_provider", "manage passkeys at the sign-in provider")
	// kipitid holds the name, language, unit and visibility of the accounts it signs in: they are edited there.
	ErrProfileAtProvider = domain.Coded(domain.ErrForbidden, "profile_at_provider", "edit your profile at the sign-in provider")
)

// Identity is someone the provider vouched for, from its ID token.
type Identity struct {
	Subject, Email, Name string
	// Admin is what the provider's groups say: it replaces the user's admin rights at every sign-in.
	Admin   bool
	IDToken string
	// SID is the provider's session the person signed in from: a sign-out of that one ends the session it starts.
	SID string
	// AuthTime is when the provider last checked who signs in: zero when it doesn't say.
	AuthTime time.Time
}

// SignInOIDC signs in the user the provider knows as id.Subject, creating them on their first sign-in, and returns
// them with a new session token. A first sign-in with the email of an account made here waits for LinkOIDC
// (ErrLinkRequired): the provider doesn't verify emails, so the email proves nothing.
func (s *Service) SignInOIDC(ctx context.Context, id Identity) (domain.User, string, error) {
	u, err := s.users.GetUserBySubject(ctx, s.oidc.Provider, id.Subject)
	switch {
	case errors.Is(err, domain.ErrNotFound):
		u, err = s.createOIDCUser(ctx, id)
	case err == nil && !u.Joined(): // a person kipitid's sync made, here for the first time
		u, err = s.joinOIDCUser(ctx, u, id)
	}
	if err != nil {
		return domain.User{}, "", err
	}
	return s.startOIDCSession(ctx, u, id)
}

// startOIDCSession signs u in as the provider said id: its groups decide admin. A link kipitid didn't take yet is
// finished first: kipitid must hold the account's friendships, or nobody could remove them.
func (s *Service) startOIDCSession(ctx context.Context, u domain.User, id Identity) (domain.User, string, error) {
	authAt := s.authAt(id)
	if revoked(u, authAt) {
		return domain.User{}, "", ErrSignInRevoked
	}
	if s.oidc.Kipitid != nil && u.LinkOwed {
		if err := s.finishLink(ctx, u.ID); err != nil {
			s.log.Warn("kipitid didn't take the friendships of a linked account: no session", "user", u.ID, "err", err)
			return domain.User{}, "", domain.ErrKipitid
		}
		u.LinkOwed = false
	}
	if u.IsAdmin != id.Admin {
		if err := s.users.SetAdmin(ctx, u.ID, id.Admin); err != nil {
			return domain.User{}, "", err
		}
		u.IsAdmin = id.Admin
	}
	_ = s.users.DeleteExpiredSessions(ctx)
	token, err := s.startSession(ctx, domain.Session{UserID: u.ID, IDToken: id.IDToken, SID: id.SID, AuthAt: authAt,
		Admin: id.Admin})
	return u, token, err
}

// authAt is when the provider checked who signs in as id. No auth time counts as checked now, and one ahead of our
// clock as now: never fresh for longer.
func (s *Service) authAt(id Identity) time.Time {
	if at := s.now(); id.AuthTime.IsZero() || !id.AuthTime.Before(at) {
		return at
	}
	return id.AuthTime
}

// revoked tells whether kipitid bans u, or signed them out everywhere after a sign-in at authAt. Both are compared to
// the second, the ID token's auth_time precision: a sign-in right after the sign-out isn't older than it.
// shortcut: a sign-out of one kipitid session leaves no mark on u, so a sign-in held from that session (waiting to
// link) still starts one; the sync's revoke ends it by its auth time if it started before the sync ran, not after.
// Keep the ended sids if that window matters.
func revoked(u domain.User, authAt time.Time) bool {
	return u.Banned || authAt.Before(u.SessionsRevokedAt.Truncate(time.Second))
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

// newEmail is id's email for a first sign-in here: ErrLinkRequired when an account made here has it.
func (s *Service) newEmail(ctx context.Context, id Identity) (string, error) {
	if id.Subject == "" {
		return "", ErrOIDCEmailMissing
	}
	email, err := normalizeEmail(id.Email)
	if err != nil {
		return "", ErrOIDCEmailMissing
	}
	if other, err := s.users.GetUserByEmail(ctx, email); err == nil && other.Subject == "" {
		return "", ErrLinkRequired
	} else if err == nil {
		return "", ErrOIDCEmailTaken
	} else if !errors.Is(err, domain.ErrNotFound) {
		return "", err
	}
	return email, nil
}

// joinOIDCUser gives u, a person kipitid's sync made, id's email: they are on kipitfit from now on.
func (s *Service) joinOIDCUser(ctx context.Context, u domain.User, id Identity) (domain.User, error) {
	email, err := s.newEmail(ctx, id)
	if err != nil {
		return domain.User{}, err
	}
	if err := s.users.JoinUser(ctx, u.ID, email); errors.Is(err, domain.ErrConflict) {
		// Signed in twice at once (the other joined them), or the email got an account since.
		if u, err := s.users.GetUser(ctx, u.ID); err == nil && u.Joined() {
			return u, nil
		}
		return domain.User{}, ErrOIDCEmailTaken
	} else if err != nil {
		return domain.User{}, err
	}
	u.Email = email
	return u, nil
}

func (s *Service) createOIDCUser(ctx context.Context, id Identity) (domain.User, error) {
	email, err := s.newEmail(ctx, id)
	if err != nil {
		return domain.User{}, err
	}
	name := []rune(strings.TrimSpace(id.Name))
	if len(name) > maxNameLength {
		name = name[:maxNameLength]
	}
	// Made while the provider isn't kipitid, the account keeps its own profile, which it owes kipitid should the
	// provider become kipitid: its sync then never widens who sees the account's workouts.
	u, err := s.users.CreateUser(ctx, domain.User{Email: email, Name: string(name), Issuer: s.oidc.Provider, Subject: id.Subject,
		IsAdmin: id.Admin, LinkOwed: s.oidc.Kipitid == nil})
	if errors.Is(err, domain.ErrConflict) {
		// Signed in twice at once (the other made the user), kipitid's sync made the person meanwhile, or the email got
		// an account since.
		if u, err := s.users.GetUserBySubject(ctx, s.oidc.Provider, id.Subject); err == nil && !u.Joined() {
			return s.joinOIDCUser(ctx, u, id)
		} else if err == nil {
			return u, nil
		}
		return domain.User{}, ErrOIDCEmailTaken
	}
	return u, err
}
