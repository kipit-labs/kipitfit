package auth

import (
	"context"
	"testing"
	"time"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

// The provider's admin is the session's, not the account's: kipitid makes someone admin only after a second factor,
// so a session signed in with a password only stays a member when another one is admin. An account made here is
// admin by its own flag, as before.
func TestAuthenticateAdmin(t *testing.T) {
	for _, tc := range []struct {
		name                 string
		subject              string
		userAdmin, sessAdmin bool
		want                 bool
	}{
		{name: "local admin", userAdmin: true, want: true},
		{name: "local member", sessAdmin: true},
		{name: "provider admin, admin session", subject: "s", userAdmin: true, sessAdmin: true, want: true},
		{name: "provider admin, member session", subject: "s", userAdmin: true},
		{name: "provider member, admin session", subject: "s", sessAdmin: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			c, users := newOIDCService(t, true)
			u, err := users.CreateUser(ctx, domain.User{Email: "a@example.com", Issuer: "https://id.example.com", Subject: tc.subject, IsAdmin: tc.userAdmin})
			if err != nil {
				t.Fatal(err)
			}
			sess := domain.Session{TokenHash: hashToken("tok"), UserID: u.ID, ExpiresAt: time.Now().Add(time.Hour), Admin: tc.sessAdmin}
			if tc.subject != "" { // the provider's sessions are signed in there
				sess.IDToken = "id-token"
			}
			_ = users.CreateSession(ctx, sess)
			me, err := c.Authenticate(ctx, "tok", "")
			if err != nil || me.IsAdmin != tc.want {
				t.Errorf("admin = %v, %v; want %v", me.IsAdmin, err, tc.want)
			}
		})
	}
}

// Each sign-in at the provider carries its own admin: a later admin sign-in elsewhere doesn't make an earlier
// member session admin.
func TestSignInOIDCSessionAdmin(t *testing.T) {
	ctx := context.Background()
	c, _ := newOIDCService(t, true)
	_, member, err := c.SignInOIDC(ctx, ana)
	if err != nil {
		t.Fatal(err)
	}
	admin := ana
	admin.Admin = true
	if _, _, err := c.SignInOIDC(ctx, admin); err != nil {
		t.Fatal(err)
	}
	if me, err := c.Authenticate(ctx, member, ""); err != nil || me.IsAdmin {
		t.Errorf("the member session: %+v, %v", me, err)
	}
}
