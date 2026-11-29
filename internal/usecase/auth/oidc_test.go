package auth

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

// newOIDCService signs in at a provider, with passwords off unless local.
func newOIDCService(t *testing.T, local bool) (*Service, *fakeUsers) {
	t.Helper()
	users := newFakeUsers()
	c := NewService(users, fakeHasher{}, &fakePasskeys{}, &fakeVerifier{}, &fakeMailer{}, "setup", "https://fit.example", true,
		OIDC{Provider: "id.example.com", LocalOff: !local}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err := c.InitAuth(context.Background()); err != nil {
		t.Fatal(err)
	}
	return c, users
}

var ana = Identity{Subject: "sub-ana", Email: " Ana@Example.com", Name: "Ana", IDToken: "id-token-1"}

// The first sign-in makes the user, keyed by subject; the next ones find them, whatever the email says now. The
// provider's groups set admin each time, and the session keeps the ID token for signing out.
func TestSignInOIDC(t *testing.T) {
	ctx := context.Background()
	c, users := newOIDCService(t, true)
	u, token, err := c.SignInOIDC(ctx, ana)
	if err != nil || u.Email != "ana@example.com" || u.Name != "Ana" || u.Subject != "sub-ana" || u.IsAdmin || u.PasswordHash != "" {
		t.Fatalf("first sign-in = %+v, %v", u, err)
	}
	again := ana
	again.Email, again.Admin, again.IDToken = "other@example.com", true, "id-token-2"
	u2, token2, err := c.SignInOIDC(ctx, again)
	if err != nil || u2.ID != u.ID || !u2.IsAdmin || len(users.users) != 1 {
		t.Fatalf("second sign-in = %+v, %v (%d users)", u2, err, len(users.users))
	}
	if !users.users[u.ID].IsAdmin {
		t.Error("admin not stored")
	}
	if _, _, err := c.SignInOIDC(ctx, ana); err != nil || users.users[u.ID].IsAdmin {
		t.Errorf("admin not taken back: %+v %v", users.users[u.ID], err)
	}
	if me, err := c.Authenticate(ctx, token, ""); err != nil || me.ID != u.ID {
		t.Errorf("session = %+v, %v", me, err)
	}
	if idToken, err := c.Logout(ctx, token2); err != nil || idToken != "id-token-2" {
		t.Errorf("logout = %q, %v", idToken, err)
	}
	if idToken, err := c.Logout(ctx, token2); err != nil || idToken != "" {
		t.Errorf("second logout = %q, %v", idToken, err)
	}
}

// Emails aren't verified at the provider: one matching an account made here is refused, never linked.
func TestSignInOIDCRefuses(t *testing.T) {
	ctx := context.Background()
	c, users := newOIDCService(t, true)
	if _, _, err := c.Setup(ctx, "setup", "ana@example.com", "Ana", pw); err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		id   Identity
		want error
	}{
		"an account made here": {ana, ErrOIDCEmailTaken},
		"no email":             {Identity{Subject: "s"}, ErrOIDCEmailMissing},
		"a bad email":          {Identity{Subject: "s", Email: "Bo <bo@example.com>"}, ErrOIDCEmailMissing},
		"no subject":           {Identity{Email: "bo@example.com"}, ErrOIDCEmailMissing},
	} {
		if _, _, err := c.SignInOIDC(ctx, tc.id); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, want %v", name, err, tc.want)
		}
	}
	if len(users.users) != 1 {
		t.Errorf("%d users", len(users.users))
	}
}

// A name too long for the app is cut, not refused: the person can't fix it here.
func TestSignInOIDCLongName(t *testing.T) {
	c, _ := newOIDCService(t, true)
	u, _, err := c.SignInOIDC(context.Background(), Identity{Subject: "s", Email: "bo@example.com", Name: strings.Repeat("é", 100)})
	if err != nil || len([]rune(u.Name)) != maxNameLength {
		t.Errorf("name = %q, %v", u.Name, err)
	}
}

// Two sign-ins of a new person at once make one user; the second finds it.
func TestSignInOIDCRace(t *testing.T) {
	c, users := newOIDCService(t, true)
	racing := &racingUsers{fakeUsers: users}
	c.users = racing
	u, _, err := c.SignInOIDC(context.Background(), ana)
	if err != nil || u.Subject != ana.Subject || len(users.users) != 1 {
		t.Errorf("raced sign-in = %+v, %v (%d users)", u, err, len(users.users))
	}
}

// racingUsers makes the user just before the sign-in does, as a sign-in running alongside would.
type racingUsers struct{ *fakeUsers }

func (r *racingUsers) CreateUser(ctx context.Context, u domain.User) (domain.User, error) {
	_, _ = r.fakeUsers.CreateUser(ctx, u)
	return r.fakeUsers.CreateUser(ctx, u)
}

// With local login off, the provider is the only way in: no setup, password, passkey, invite or reset.
func TestLocalLoginOff(t *testing.T) {
	ctx := context.Background()
	c, _ := newOIDCService(t, false)
	st, err := c.AuthState(ctx, "")
	if err != nil || st.SetupRequired || st.LocalLogin || st.RegistrationOpen || st.Passkeys || st.OIDC != "id.example.com" {
		t.Fatalf("state = %+v, %v", st, err)
	}
	admin, _, err := c.SignInOIDC(ctx, Identity{Subject: "s", Email: "admin@example.com", Admin: true})
	if err != nil {
		t.Fatal(err)
	}
	for name, call := range map[string]func() error{
		"setup":    func() error { _, _, err := c.Setup(ctx, "setup", "a@example.com", "", pw); return err },
		"login":    func() error { _, _, err := c.Login(ctx, "admin@example.com", pw); return err },
		"register": func() error { _, _, err := c.Register(ctx, "b@example.com", "", pw); return err },
		"invite":   func() error { _, err := c.CreateInvite(ctx, admin, "c@example.com"); return err },
		"accept":   func() error { _, _, err := c.AcceptInvite(ctx, "token", "", pw); return err },
		"forgot":   func() error { return c.ForgotPassword(ctx, "admin@example.com") },
		"reset":    func() error { _, _, err := c.ResetPassword(ctx, "token", pw); return err },
		"passkey":  func() error { _, err := c.BeginPasskeyLogin(ctx); return err },
		"passkey answer": func() error {
			_, _, err := c.FinishPasskeyLogin(ctx, "ceremony", nil)
			return err
		},
	} {
		if err := call(); !errors.Is(err, ErrLocalLoginOff) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// Local login on, the provider is offered next to passwords.
func TestLocalLoginOn(t *testing.T) {
	c, _ := newOIDCService(t, true)
	st, err := c.AuthState(context.Background(), "")
	if err != nil || !st.SetupRequired || !st.LocalLogin || st.OIDC != "id.example.com" {
		t.Fatalf("state = %+v, %v", st, err)
	}
}
