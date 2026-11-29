package auth

import (
	"context"
	"time"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

const (
	// touchEvery is how stale a session's last use may get before it is written again: not on every request.
	touchEvery   = 5 * time.Minute
	maxUserAgent = 300
)

// Session is one of my signed-in browsers. Its ID is the token's hash: it names the session without signing in.
type Session struct {
	ID         string    `json:"id"`
	UserAgent  string    `json:"userAgent"`
	CreatedAt  time.Time `json:"createdAt"`
	LastSeenAt time.Time `json:"lastSeenAt,omitzero"`
	Current    bool      `json:"current"`
}

// touch records a use of sess, unless it was recorded a moment ago from the same browser.
func (s *Service) touch(ctx context.Context, sess domain.Session, userAgent string) {
	if len(userAgent) > maxUserAgent {
		userAgent = userAgent[:maxUserAgent]
	}
	if time.Since(sess.LastSeenAt) < touchEvery && (userAgent == "" || userAgent == sess.UserAgent) {
		return
	}
	if err := s.users.TouchSession(ctx, sess.TokenHash, userAgent, time.Now()); err != nil {
		s.log.Warn("record session use", "err", err) // the request goes on: the list is only a little stale
	}
}

// Sessions lists my signed-in browsers, the last used first; currentToken's is marked.
func (s *Service) Sessions(ctx context.Context, me domain.User, currentToken string) ([]Session, error) {
	list, err := s.users.ListSessions(ctx, me.ID)
	if err != nil {
		return nil, err
	}
	cur := hashToken(currentToken)
	out := make([]Session, len(list))
	for i, x := range list {
		out[i] = Session{ID: x.TokenHash, UserAgent: x.UserAgent, CreatedAt: x.CreatedAt, LastSeenAt: x.LastSeenAt, Current: x.TokenHash == cur}
	}
	return out, nil
}

// SignOutSession ends one of my sessions by ID, and tells whether it was currentToken's. Someone else's is left alone.
func (s *Service) SignOutSession(ctx context.Context, me domain.User, id, currentToken string) (bool, error) {
	return id == hashToken(currentToken), s.users.DeleteUserSession(ctx, me.ID, id)
}

// SignOutOthers ends all my sessions but currentToken's.
func (s *Service) SignOutOthers(ctx context.Context, me domain.User, currentToken string) error {
	return s.users.DeleteOtherSessions(ctx, me.ID, hashToken(currentToken))
}

// CheckPassword is ErrWrongPassword unless password is me's, for what needs it typed again.
func (s *Service) CheckPassword(me domain.User, password string) error {
	if s.hasher.Compare(me.PasswordHash, password) != nil {
		return ErrWrongPassword
	}
	return nil
}

// SignInAs starts a session for a user another way of signing in (a passkey) vouched for.
func (s *Service) SignInAs(ctx context.Context, userID string) (domain.User, string, error) {
	u, err := s.users.GetUser(ctx, userID)
	if err != nil {
		return domain.User{}, "", err
	}
	_ = s.users.DeleteExpiredSessions(ctx)
	token, err := s.newSession(ctx, u.ID)
	return u, token, err
}
