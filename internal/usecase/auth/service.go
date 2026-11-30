package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/mail"
	"net/url"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

// Service signs people up and in: the first admin, invites, sessions, and
// each user's own settings.
type Service struct {
	users           domain.UserRepository
	hasher          domain.PasswordHasher
	passkeys        domain.PasskeyRepository
	verifier        domain.PasskeyVerifier // nil: passkeys off
	mailer          domain.Mailer          // nil: no email
	sends           sync.WaitGroup         // reset emails on their way
	ceremonies      ceremonies
	configuredToken string
	appURL          string
	// registration lets anyone sign up once the admin exists.
	registration bool
	oidc         OIDC
	log          *slog.Logger
	now          func() time.Time
	// dummyHash keeps login timing the same whether or not the user exists.
	dummyHash func() string

	setupMu    sync.Mutex
	setupToken string
}

// NewService builds the service. verifier is nil when passkeys can't work at appURL, mailer when the hoster set no
// SMTP server; setupToken replaces the random
// token the first admin needs when set; appURL starts invite links; registration lets anyone sign up, else only
// invites do; oidc is the provider people sign in at, if any.
func NewService(users domain.UserRepository, hasher domain.PasswordHasher, passkeys domain.PasskeyRepository, verifier domain.PasskeyVerifier,
	mailer domain.Mailer, setupToken, appURL string, registration bool, oidc OIDC, log *slog.Logger) *Service {
	return &Service{users: users, hasher: hasher, passkeys: passkeys, verifier: verifier, mailer: mailer, ceremonies: ceremonies{now: time.Now, open: map[string]ceremony{}},
		configuredToken: setupToken, appURL: appURL, registration: registration, oidc: oidc, log: log, now: time.Now,
		dummyHash: sync.OnceValue(func() string {
			hash, _ := hasher.Hash("kipitfit-dummy-password")
			return hash
		})}
}

const (
	SessionTTL        = 30 * 24 * time.Hour
	minPasswordLength = 10
	// bcrypt ignores everything past 72 bytes; refuse rather than truncate.
	maxPasswordBytes = 72
	maxNameLength    = 80
)

type AuthState struct {
	SetupRequired bool `json:"setupRequired"`
	// RegistrationOpen is whether the sign-up form takes new accounts.
	RegistrationOpen bool `json:"registrationOpen"`
	// Passkeys and Mail are whether the server can use them: the sign-in page offers them.
	Passkeys bool `json:"passkeys"`
	Mail     bool `json:"mail"`
	// OIDC names the provider to sign in at, "" when there is none; LocalLogin is whether passwords sign in too.
	OIDC       string `json:"oidc,omitempty"`
	LocalLogin bool   `json:"localLogin"`
	// Account is kipitid's account page, when the provider is kipitid: the accounts it signs in edit their profile
	// there. It names kipitfit's client, so the page links back here.
	Account string       `json:"account,omitempty"`
	User    *domain.User `json:"user,omitempty"`
}

// InitAuth creates the one-time token required to create the first admin,
// so whoever reaches a fresh instance first can't claim it without access to
// the server logs.
func (s *Service) InitAuth(ctx context.Context) error {
	if s.oidc.LocalOff { // admins come from the provider's groups
		return nil
	}
	n, err := s.users.CountUsers(ctx)
	if err != nil || n > 0 {
		return err
	}
	token := s.configuredToken
	if token == "" {
		token = randomToken(16)
	}
	s.setupMu.Lock()
	s.setupToken = token
	s.setupMu.Unlock()
	s.log.Warn("no admin account yet: open the app and use this setup token", "setup_token", token)
	return nil
}

func (s *Service) AuthState(ctx context.Context, sessionToken string) (AuthState, error) {
	n, err := s.users.CountUsers(ctx)
	if err != nil {
		return AuthState{}, err
	}
	local := !s.oidc.LocalOff
	if n == 0 && local {
		return AuthState{SetupRequired: true, OIDC: s.oidc.Provider, LocalLogin: true}, nil
	}
	st := AuthState{RegistrationOpen: s.registration && local, Passkeys: s.verifier != nil && local, Mail: s.mailer != nil,
		OIDC: s.oidc.Provider, LocalLogin: local}
	if s.oidc.Kipitid != nil {
		st.Account = strings.TrimSuffix(s.oidc.Provider, "/") + "/account?" + url.Values{"from": {s.oidc.ClientID}}.Encode()
	}
	u, err := s.Authenticate(ctx, sessionToken, "")
	if errors.Is(err, domain.ErrUnauthorized) {
		return st, nil
	}
	if err != nil {
		return AuthState{}, err
	}
	st.User = &u
	return st, nil
}

// Setup creates the first admin account and returns a session token.
func (s *Service) Setup(ctx context.Context, setupToken, email, name, password string) (domain.User, string, error) {
	if s.oidc.LocalOff {
		return domain.User{}, "", ErrLocalLoginOff
	}
	s.setupMu.Lock()
	defer s.setupMu.Unlock()

	if n, err := s.users.CountUsers(ctx); err != nil {
		return domain.User{}, "", err
	} else if n > 0 {
		return domain.User{}, "", ErrSetupDone
	}
	if s.setupToken == "" || subtle.ConstantTimeCompare([]byte(strings.TrimSpace(setupToken)), []byte(s.setupToken)) != 1 {
		return domain.User{}, "", ErrWrongSetupToken
	}
	email, err := normalizeEmail(email)
	if err != nil {
		return domain.User{}, "", err
	}
	u, err := s.newUser(email, name, password)
	if err != nil {
		return domain.User{}, "", err
	}
	u.IsAdmin = true
	if u, err = s.users.CreateUser(ctx, u); err != nil {
		return domain.User{}, "", err
	}
	s.setupToken = ""
	token, err := s.newSession(ctx, u.ID)
	return u, token, err
}

// Register creates an account for anyone when registration is on, once the
// admin exists (the first account needs the setup token), and returns it with
// a session token. There is no mail yet, so the email isn't verified.
func (s *Service) Register(ctx context.Context, email, name, password string) (domain.User, string, error) {
	if s.oidc.LocalOff {
		return domain.User{}, "", ErrLocalLoginOff
	}
	if !s.registration {
		return domain.User{}, "", ErrRegistrationClosed
	}
	if n, err := s.users.CountUsers(ctx); err != nil {
		return domain.User{}, "", err
	} else if n == 0 {
		return domain.User{}, "", ErrRegistrationClosed
	}
	email, err := normalizeEmail(email)
	if err != nil {
		return domain.User{}, "", err
	}
	if _, err := s.users.GetUserByEmail(ctx, email); err == nil {
		return domain.User{}, "", ErrEmailTaken
	} else if !errors.Is(err, domain.ErrNotFound) {
		return domain.User{}, "", err
	}
	u, err := s.newUser(email, name, password)
	if err != nil {
		return domain.User{}, "", err
	}
	u, err = s.users.CreateUser(ctx, u)
	if errors.Is(err, domain.ErrConflict) { // signed up twice at once
		return domain.User{}, "", ErrEmailTaken
	}
	if err != nil {
		return domain.User{}, "", err
	}
	token, err := s.newSession(ctx, u.ID)
	return u, token, err
}

// Login checks an email and password and returns the user and a new session token.
func (s *Service) Login(ctx context.Context, email, password string) (domain.User, string, error) {
	if s.oidc.LocalOff {
		return domain.User{}, "", ErrLocalLoginOff
	}
	u, err := s.users.GetUserByEmail(ctx, strings.ToLower(strings.TrimSpace(email)))
	if errors.Is(err, domain.ErrNotFound) {
		_ = s.hasher.Compare(s.dummyHash(), password)
		return domain.User{}, "", ErrWrongCredentials
	}
	if err != nil {
		return domain.User{}, "", err
	}
	// An account the provider made signs in only there, whatever password it got: checked against the dummy hash,
	// it takes as long as any other.
	hash := u.PasswordHash
	if u.Subject != "" {
		hash = s.dummyHash()
	}
	if s.hasher.Compare(hash, password) != nil || u.Subject != "" {
		return domain.User{}, "", ErrWrongCredentials
	}
	_ = s.users.DeleteExpiredSessions(ctx)
	token, err := s.newSession(ctx, u.ID)
	return u, token, err
}

// Authenticate returns the user a session token belongs to, and records the use with the browser's user agent ("" if
// unknown) for the sessions list.
func (s *Service) Authenticate(ctx context.Context, sessionToken, userAgent string) (domain.User, error) {
	if sessionToken == "" {
		return domain.User{}, ErrSignedOut
	}
	sess, err := s.users.GetSession(ctx, hashToken(sessionToken))
	if errors.Is(err, domain.ErrNotFound) {
		return domain.User{}, ErrSignedOut
	}
	if err != nil {
		return domain.User{}, err
	}
	s.touch(ctx, sess, userAgent)
	u, err := s.users.GetUser(ctx, sess.UserID)
	if errors.Is(err, domain.ErrNotFound) {
		return domain.User{}, ErrSignedOut
	}
	// A password's session holds only while passwords sign the account in: not once the provider does, nor with local
	// login off. Linking ends them too; this covers sessions from before a restart and a link racing a sign-in.
	if err == nil && sess.IDToken == "" && (s.oidc.LocalOff || u.Subject != "") {
		return domain.User{}, ErrSignedOut
	}
	// kipitid's ban or sign-out everywhere, as its sync kept them, ends a session its revoke missed (a sign-in held past
	// it): for good, or lifting the ban would bring it back. Refused anyway should the delete fail.
	if err == nil && u.Subject != "" && sess.IDToken != "" && revoked(u, sess.AuthAt) {
		_ = s.users.DeleteSession(ctx, sess.TokenHash)
		return domain.User{}, ErrSignedOut
	}
	if u.Subject != "" { // the provider's admin holds for the sign-in it said so at, not every session of the account
		u.IsAdmin = u.IsAdmin && sess.Admin
	}
	return u, err
}

// Logout ends the session, and returns the provider's ID token it was signed in with ("" for any other), to sign out
// there too.
func (s *Service) Logout(ctx context.Context, sessionToken string) (string, error) {
	if sessionToken == "" {
		return "", nil
	}
	sess, err := s.users.GetSession(ctx, hashToken(sessionToken))
	if err != nil && !errors.Is(err, domain.ErrNotFound) {
		return "", err
	}
	return sess.IDToken, s.users.DeleteSession(ctx, hashToken(sessionToken))
}

func (s *Service) newSession(ctx context.Context, userID string) (string, error) {
	return s.startSession(ctx, domain.Session{UserID: userID})
}

// startSession signs userID in; idToken is the provider's, for a sign-in there.
// startSession stores sess (its user, and what the provider said for one signed in there) under a new token.
func (s *Service) startSession(ctx context.Context, sess domain.Session) (string, error) {
	token := randomToken(32)
	sess.TokenHash, sess.ExpiresAt = hashToken(token), time.Now().Add(SessionTTL)
	return token, s.users.CreateSession(ctx, sess)
}

// newUser checks name and password and hashes the password.
func (s *Service) newUser(email, name, password string) (domain.User, error) {
	name = strings.TrimSpace(name)
	if utf8.RuneCountInString(name) > maxNameLength {
		return domain.User{}, ErrNameTooLong
	}
	if err := validatePassword(password); err != nil {
		return domain.User{}, err
	}
	hash, err := s.hasher.Hash(password)
	if err != nil {
		return domain.User{}, err
	}
	return domain.User{Email: email, Name: name, PasswordHash: hash}, nil
}

func validatePassword(p string) error {
	if utf8.RuneCountInString(p) < minPasswordLength {
		return errPasswordShort
	}
	if len(p) > maxPasswordBytes {
		return errPasswordLong
	}
	return nil
}

// normalizeEmail lowercases a bare address ("a@b.c"), refusing anything else.
func normalizeEmail(email string) (string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if a, err := mail.ParseAddress(email); err != nil || a.Address != email {
		return "", ErrInvalidEmail
	}
	return email, nil
}

func randomToken(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b) // never fails (crypto/rand panics on failure since Go 1.24)
	return base64.RawURLEncoding.EncodeToString(b)
}

func hashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
