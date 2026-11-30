package auth

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

// bo has an account made here, before the provider: the identity below is his first sign-in there.
var bo = Identity{Subject: "sub-bo", Email: "Bo@Example.com", Name: "Bo at kipitid", IDToken: "id-token-bo"}

// newLinkService has the admin and bo's account made here, with a passkey; passwords are on unless localOff.
func newLinkService(t *testing.T, localOff bool) (*Service, *fakeUsers, domain.User) {
	t.Helper()
	c, users := newOIDCService(t, true)
	ctx := context.Background()
	if _, _, err := c.Setup(ctx, "setup", "admin@example.com", "Admin", pw); err != nil {
		t.Fatal(err)
	}
	me, _, err := c.Register(ctx, "bo@example.com", "Bo", pw)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.passkeys.CreatePasskey(ctx, domain.Passkey{UserID: me.ID, CredentialID: "cred-bo"}); err != nil {
		t.Fatal(err)
	}
	c.oidc.LocalOff = localOff
	return c, users, me
}

// A first sign-in with the email of an account made here makes no account and signs no one in: it waits to be linked.
// One with the email of an account the provider signs in as someone else is refused.
func TestSignInOIDCNeedsLink(t *testing.T) {
	ctx := context.Background()
	c, users, _ := newLinkService(t, false)
	if _, _, err := c.SignInOIDC(ctx, bo); !errors.Is(err, ErrLinkRequired) {
		t.Errorf("sign-in = %v, want %v", err, ErrLinkRequired)
	}
	if _, _, err := c.SignInOIDC(ctx, Identity{Subject: "sub-ana", Email: "ana@example.com"}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := c.SignInOIDC(ctx, Identity{Subject: "sub-eve", Email: "ana@example.com"}); !errors.Is(err, ErrOIDCEmailTaken) {
		t.Errorf("another subject's email = %v", err)
	}
	if len(users.users) != 3 || len(users.sessions) != 3 {
		t.Errorf("%d users, %d sessions", len(users.users), len(users.sessions))
	}
}

// Linking needs the account's password, or one of its passkeys: never the email alone. A right one links the account
// once and signs it in as the provider's, fresh for reauthWindow after the provider checked who signed in.
func TestLinkOIDC(t *testing.T) {
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	byPassword := func(password string) func(*Service, Identity) (domain.User, string, error) {
		return func(c *Service, id Identity) (domain.User, string, error) {
			return c.LinkOIDC(context.Background(), id, password)
		}
	}
	byPasskey := func(credentialID string) func(*Service, Identity) (domain.User, string, error) {
		return func(c *Service, id Identity) (domain.User, string, error) {
			p, err := c.BeginPasskeyLink(context.Background())
			if err != nil {
				return domain.User{}, "", err
			}
			return c.LinkOIDCPasskey(context.Background(), id, p.Ceremony, []byte(credentialID))
		}
	}
	for _, tc := range []struct {
		name     string
		id       Identity
		link     func(*Service, Identity) (domain.User, string, error)
		setup    func(*Service, *fakeUsers, domain.User)
		want     error
		localOff bool
		// later is how long after linking the account deletes itself; fresh is whether that needs no new sign-in.
		later time.Duration
		fresh bool
	}{
		{name: "the right password", id: bo, link: byPassword(pw), later: 9 * time.Minute, fresh: true},
		{name: "a sign-in at the provider of 5 minutes ago", id: withAuthTime(bo, now.Add(-5*time.Minute)), link: byPassword(pw),
			later: 6 * time.Minute},
		{name: "a provider's clock ahead", id: withAuthTime(bo, now.Add(time.Hour)), link: byPassword(pw), later: 11 * time.Minute},
		{name: "its passkey", id: bo, link: byPasskey("cred-bo"), later: 9 * time.Minute, fresh: true},
		{name: "local login off", id: bo, link: byPassword(pw), localOff: true, later: time.Minute, fresh: true},
		{name: "its passkey with local login off", id: bo, link: byPasskey("cred-bo"), localOff: true, later: time.Minute, fresh: true},
		{name: "a wrong password", id: bo, link: byPassword("not my password"), want: ErrWrongCredentials},
		{name: "someone else's passkey", id: bo, link: byPasskey("cred-admin"), want: ErrPasskeyUnknown},
		{name: "an unknown passkey", id: bo, link: byPasskey("cred-none"), want: ErrPasskeyUnknown},
		{name: "an expired passkey prompt", id: bo, want: ErrPasskeyUnknown, link: func(c *Service, id Identity) (domain.User, string, error) {
			p, _ := c.BeginPasskeyLink(context.Background())
			c.ceremonies.now = func() time.Time { return now.Add(ceremonyTTL) }
			return c.LinkOIDCPasskey(context.Background(), id, p.Ceremony, []byte("cred-bo"))
		}},
		{name: "no subject", id: Identity{Email: bo.Email}, link: byPassword(pw), want: ErrOIDCEmailMissing},
		{name: "a bad email", id: Identity{Subject: "sub-bo", Email: "Bo <bo@example.com>"}, link: byPassword(pw), want: ErrOIDCEmailMissing},
		{name: "the account is gone", id: bo, link: byPassword(pw), want: ErrLinkExpired,
			setup: func(_ *Service, users *fakeUsers, u domain.User) { delete(users.users, u.ID) }},
		{name: "the account was linked since", id: bo, link: byPassword(pw), want: ErrLinkExpired,
			setup: func(_ *Service, users *fakeUsers, u domain.User) {
				_ = users.LinkSubject(context.Background(), u.ID, "https://id.example.com", "sub-eve", false)
			}},
		{name: "the subject got an account since", id: bo, link: byPassword(pw), want: ErrLinkExpired,
			setup: func(c *Service, _ *fakeUsers, _ domain.User) {
				_, _, _ = c.SignInOIDC(context.Background(), Identity{Subject: bo.Subject, Email: "bo.new@example.com"})
			}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			c, users, me := newLinkService(t, tc.localOff)
			c.now = func() time.Time { return now }
			c.ceremonies.now = c.now
			admin, _ := users.GetUserByEmail(ctx, "admin@example.com")
			_, _ = c.passkeys.CreatePasskey(ctx, domain.Passkey{UserID: admin.ID, CredentialID: "cred-admin"})
			if tc.setup != nil {
				tc.setup(c, users, me)
			}
			u, token, err := tc.link(c, tc.id)
			if !errors.Is(err, tc.want) {
				t.Fatalf("link = %v, want %v", err, tc.want)
			}
			if tc.want != nil {
				if got, err := users.GetUser(ctx, me.ID); err == nil && got.Subject == bo.Subject {
					t.Errorf("linked: %+v", got)
				}
				return
			}
			if u.ID != me.ID || u.Subject != bo.Subject || u.Issuer != "https://id.example.com" || u.Name != "Bo" || u.Email != "bo@example.com" ||
				u.PasswordHash != "" {
				t.Errorf("linked as %+v", u)
			}
			if got, err := users.GetUserBySubject(ctx, "https://id.example.com", bo.Subject); err != nil || got.ID != me.ID {
				t.Errorf("by subject = %+v, %v", got, err)
			}
			if sess := users.sessions[hashToken(token)]; sess.UserID != me.ID || sess.IDToken != bo.IDToken {
				t.Errorf("session = %+v", sess)
			}
			// Every session from before (its password's) ended: whoever had the password is out.
			for h, sess := range users.sessions {
				if sess.UserID == me.ID && h != hashToken(token) {
					t.Errorf("a session from before linking: %+v", sess)
				}
			}
			now = now.Add(tc.later)
			var want error = ErrReauthRequired
			if tc.fresh {
				want = nil
			}
			if err := c.DeleteMe(ctx, u, token, ""); !errors.Is(err, want) {
				t.Errorf("delete %v later = %v, want %v", tc.later, err, want)
			}
		})
	}
}

func withAuthTime(id Identity, at time.Time) Identity {
	id.AuthTime = at
	return id
}

// Once linked, the account is the provider's: its password and passkeys no longer sign in, it signs in there as the
// same account, and the provider's groups decide whether it is admin.
func TestLinkedAccount(t *testing.T) {
	ctx := context.Background()
	c, users, me := newLinkService(t, false)
	if _, _, err := c.LinkOIDC(ctx, bo, pw); err != nil {
		t.Fatal(err)
	}
	if _, _, err := c.Login(ctx, "bo@example.com", pw); !errors.Is(err, ErrWrongCredentials) {
		t.Errorf("password sign-in = %v", err)
	}
	p, err := c.BeginPasskeyLogin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := c.FinishPasskeyLogin(ctx, p.Ceremony, []byte("cred-bo")); !errors.Is(err, ErrPasskeyUnknown) {
		t.Errorf("passkey sign-in = %v", err)
	}
	if _, err := c.Passkeys(ctx, users.users[me.ID]); !errors.Is(err, ErrPasskeysAtProvider) {
		t.Errorf("passkeys = %v", err)
	}
	if _, _, err := c.LinkOIDC(ctx, bo, pw); !errors.Is(err, ErrLinkExpired) {
		t.Errorf("linked twice = %v", err)
	}
	again := bo
	again.Admin = true
	u, _, err := c.SignInOIDC(ctx, again)
	if err != nil || u.ID != me.ID || !u.IsAdmin || len(users.users) != 2 {
		t.Errorf("next sign-in = %+v, %v (%d users)", u, err, len(users.users))
	}
}

// Two links of one account at once (two browsers, each with its own sign-in at the provider) link it once.
func TestLinkOIDCRace(t *testing.T) {
	c, users, me := newLinkService(t, false)
	c.users = &linkRace{fakeUsers: users}
	if _, _, err := c.LinkOIDC(context.Background(), bo, pw); !errors.Is(err, ErrLinkExpired) {
		t.Errorf("link = %v", err)
	}
	if got := users.users[me.ID]; got.Subject != "sub-other" {
		t.Errorf("linked to %q", got.Subject)
	}
	if len(users.sessions) != 2 {
		t.Errorf("%d sessions", len(users.sessions))
	}
}

// linkRace links the account to another sign-in just before the link does, as a link running alongside would.
type linkRace struct{ *fakeUsers }

func (r *linkRace) LinkSubject(ctx context.Context, id, issuer, _ string, kipitid bool) error {
	_ = r.fakeUsers.LinkSubject(ctx, id, issuer, "sub-other", kipitid)
	return r.fakeUsers.LinkSubject(ctx, id, issuer, bo.Subject, kipitid)
}

// Only a sign-in at the provider (a session with its ID token) holds for an account the provider signs in, or for
// any account once local login is off: a password session from before, or one that raced a link, signs no one in.
func TestAuthenticateNeedsProviderSession(t *testing.T) {
	for _, tc := range []struct {
		name               string
		localOff, provider bool // provider: the account has a subject
		idToken            string
		want               error
	}{
		{name: "a password session"},
		{name: "a provider session", provider: true, idToken: "id-token"},
		{name: "a password session of an account linked since", provider: true, want: ErrSignedOut},
		{name: "a password session with local login off", localOff: true, want: ErrSignedOut},
		{name: "a provider session with local login off", localOff: true, provider: true, idToken: "id-token"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			c, users := newOIDCService(t, !tc.localOff)
			u := domain.User{Email: "a@example.com", PasswordHash: "x"}
			if tc.provider {
				u.Issuer, u.Subject = "https://id.example.com", "sub-a"
			}
			u, _ = users.CreateUser(ctx, u)
			_ = users.CreateSession(ctx, domain.Session{TokenHash: hashToken("tok"), UserID: u.ID, ExpiresAt: time.Now().Add(time.Hour), IDToken: tc.idToken})
			if _, err := c.Authenticate(ctx, "tok", ""); !errors.Is(err, tc.want) {
				t.Errorf("authenticate = %v, want %v", err, tc.want)
			}
		})
	}
}
