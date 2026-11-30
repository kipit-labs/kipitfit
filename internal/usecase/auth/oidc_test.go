package auth

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

// newOIDCService signs in at a provider, with passwords off unless local.
func newOIDCService(t *testing.T, local bool) (*Service, *fakeUsers) {
	t.Helper()
	users := newFakeUsers()
	c := NewService(users, fakeHasher{}, &fakePasskeys{}, &fakeVerifier{}, &fakeMailer{}, "setup", "https://fit.example", true,
		OIDC{Provider: "https://id.example.com", LocalOff: !local}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err := c.InitAuth(context.Background()); err != nil {
		t.Fatal(err)
	}
	return c, users
}

var ana = Identity{Subject: "sub-ana", Email: " Ana@Example.com", Name: "Ana", IDToken: "id-token-1"}

// The first sign-in makes the user, keyed by subject; the next ones find them, whatever the email says now. The
// provider's groups set admin each time, and the session keeps the ID token for signing out and the provider's session
// it came from, for signing out of that one.
func TestSignInOIDC(t *testing.T) {
	ctx := context.Background()
	c, users := newOIDCService(t, true)
	u, token, err := c.SignInOIDC(ctx, ana)
	if err != nil || u.Email != "ana@example.com" || u.Name != "Ana" || u.Subject != "sub-ana" || u.IsAdmin || u.PasswordHash != "" {
		t.Fatalf("first sign-in = %+v, %v", u, err)
	}
	again := ana
	again.Email, again.Admin, again.IDToken, again.SID = "other@example.com", true, "id-token-2", "sid-2"
	u2, token2, err := c.SignInOIDC(ctx, again)
	if err != nil || u2.ID != u.ID || !u2.IsAdmin || len(users.users) != 1 {
		t.Fatalf("second sign-in = %+v, %v (%d users)", u2, err, len(users.users))
	}
	if sid := users.sessions[hashToken(token2)].SID; sid != "sid-2" {
		t.Errorf("session's sid = %q", sid)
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

// Emails aren't verified at the provider: one matching an account made here is never linked by itself.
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
		"an account made here": {ana, ErrLinkRequired},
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
	if err != nil || st.SetupRequired || st.LocalLogin || st.RegistrationOpen || st.Passkeys || st.OIDC != "https://id.example.com" ||
		st.Account != "" { // not kipitid: no account page to link to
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
	if err != nil || !st.SetupRequired || !st.LocalLogin || st.OIDC != "https://id.example.com" {
		t.Fatalf("state = %+v, %v", st, err)
	}
}

// An account the provider made has no password: it deletes itself after a fresh sign-in there, within reauthWindow
// of when the provider says the person last proved who they are, never on an old session.
func TestDeleteMeWithoutPassword(t *testing.T) {
	start := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name string
		// authAgo is how long before the sign-in the provider last checked the person; later is how long after
		// the sign-in they delete.
		authAgo, later time.Duration
		token          string // "" for the session's own
		want           error
	}{
		{name: "right after a fresh sign-in"},
		{name: "nine minutes later", later: 9 * time.Minute},
		{name: "eleven minutes later", later: 11 * time.Minute, want: ErrReauthRequired},
		{name: "a sign-in on an old check at the provider", authAgo: time.Hour, want: ErrReauthRequired},
		{name: "a session that ended", token: "gone", want: ErrReauthRequired},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			c, users := newOIDCService(t, true)
			now := start
			c.now = func() time.Time { return now }
			id := ana
			id.AuthTime = start.Add(-tc.authAgo)
			me, token, err := c.SignInOIDC(ctx, id)
			if err != nil {
				t.Fatal(err)
			}
			if tc.token != "" {
				token = tc.token
			}
			now = start.Add(tc.later)
			err = c.DeleteMe(ctx, me, token, "")
			if !errors.Is(err, tc.want) {
				t.Fatalf("delete = %v, want %v", err, tc.want)
			}
			if _, gone := users.users[me.ID]; gone == (tc.want == nil) {
				t.Errorf("deleted: %v", !gone)
			}
		})
	}
}

// A provider's clock ahead of ours doesn't make a sign-in fresh for longer.
func TestSignInOIDCAuthTimeAhead(t *testing.T) {
	ctx := context.Background()
	c, _ := newOIDCService(t, true)
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	c.now = func() time.Time { return now }
	id := ana
	id.AuthTime = now.Add(time.Hour)
	me, token, err := c.SignInOIDC(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(11 * time.Minute)
	if err := c.DeleteMe(ctx, me, token, ""); !errors.Is(err, ErrReauthRequired) {
		t.Errorf("delete = %v", err)
	}
}

// Passkeys of an account the provider made are the provider's: every passkey call is refused.
func TestPasskeysAtProvider(t *testing.T) {
	ctx := context.Background()
	c, _ := newOIDCService(t, true)
	me, _, err := c.SignInOIDC(ctx, ana)
	if err != nil {
		t.Fatal(err)
	}
	for name, call := range map[string]func() error{
		"list":   func() error { _, err := c.Passkeys(ctx, me); return err },
		"begin":  func() error { _, err := c.BeginPasskey(ctx, me, ""); return err },
		"finish": func() error { _, err := c.FinishPasskey(ctx, me, "ceremony", "Key", nil); return err },
		"delete": func() error { return c.DeletePasskey(ctx, me, "id") },
	} {
		if err := call(); !errors.Is(err, ErrPasskeysAtProvider) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// An account kipitid made signs in only there, with local login on too: someone who made it with another person's
// email at kipitid can't share it with them through a reset here, nor through a password set some other way.
func TestOIDCAccountNoLocalLogin(t *testing.T) {
	ctx := context.Background()
	c, users := newOIDCService(t, true)
	me, _, err := c.SignInOIDC(ctx, ana)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.ForgotPassword(ctx, "ana@example.com"); err != nil {
		t.Errorf("forgot = %v, want the same answer as for anyone", err)
	}
	c.Wait()
	if sent := c.mailer.(*fakeMailer).sent; len(sent) != 0 || len(users.resets) != 0 {
		t.Errorf("sent %+v, resets %+v", sent, users.resets)
	}
	// A reset link from before (or made any other way) doesn't set a password either.
	if err := users.CreatePasswordReset(ctx, domain.PasswordReset{TokenHash: hashToken("old"), UserID: me.ID, ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := c.ResetPassword(ctx, "old", "a long new password"); !errors.Is(err, ErrInvalidReset) {
		t.Errorf("reset = %v", err)
	}
	if users.users[me.ID].PasswordHash != "" {
		t.Error("the reset set a password")
	}
	_ = users.SetPassword(ctx, me.ID, "hashed:a long new password")
	if _, _, err := c.Login(ctx, "ana@example.com", "a long new password"); !errors.Is(err, ErrWrongCredentials) {
		t.Errorf("login = %v", err)
	}
}

// A subject is the provider's: the same one from another issuer (a provider swapped in the config) is someone else.
func TestSignInOIDCIssuer(t *testing.T) {
	ctx := context.Background()
	c, users := newOIDCService(t, true)
	other, err := users.CreateUser(ctx, domain.User{Email: "someone@other.example", Issuer: "https://other.example", Subject: ana.Subject})
	if err != nil {
		t.Fatal(err)
	}
	me, _, err := c.SignInOIDC(ctx, ana)
	if err != nil || me.ID == other.ID || me.Issuer != "https://id.example.com" {
		t.Fatalf("signed in as %+v, %v", me, err)
	}
	if again, _, err := c.SignInOIDC(ctx, ana); err != nil || again.ID != me.ID {
		t.Errorf("next sign-in as %+v, %v", again, err)
	}
}
