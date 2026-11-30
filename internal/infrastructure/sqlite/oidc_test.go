package sqlite

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

// Users are found by their provider's issuer and subject, unique per user: a subject is only unique at its issuer.
// Accounts made here have neither, and any number of them.
const idp = "https://id.example.com"

func TestUserSubject(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	if _, err := s.CreateUser(ctx, domain.User{Email: "a@b.c", PasswordHash: "h"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateUser(ctx, domain.User{Email: "b@b.c", PasswordHash: "h"}); err != nil {
		t.Fatalf("a second account without a subject: %v", err)
	}
	ana, err := s.CreateUser(ctx, domain.User{Email: "ana@b.c", Issuer: idp, Subject: "sub-ana", IsAdmin: true})
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.GetUserBySubject(ctx, idp, "sub-ana")
	if err != nil || got.ID != ana.ID || got.Issuer != idp || got.Subject != "sub-ana" || got.PasswordHash != "" || !got.IsAdmin {
		t.Fatalf("by subject = %+v, %v", got, err)
	}
	if _, err := s.GetUserBySubject(ctx, idp, ""); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("empty subject: %v", err)
	}
	if _, err := s.GetUserBySubject(ctx, "https://other.example", "sub-ana"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("another issuer's subject: %v", err)
	}
	if _, err := s.CreateUser(ctx, domain.User{Email: "other@b.c", Issuer: idp, Subject: "sub-ana"}); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("subject reused: %v", err)
	}
	other, err := s.CreateUser(ctx, domain.User{Email: "other@b.c", Issuer: "https://other.example", Subject: "sub-ana"})
	if err != nil {
		t.Fatalf("the subject at another issuer: %v", err)
	}
	if got, err := s.GetUserBySubject(ctx, "https://other.example", "sub-ana"); err != nil || got.ID != other.ID {
		t.Errorf("by the other issuer = %+v, %v", got, err)
	}
}

// A session keeps the ID token it was signed in with, when the provider last checked who signed in and whether it
// said admin; a session signed in here has none of them.
func TestSessionIDToken(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	u, _ := s.CreateUser(ctx, domain.User{Email: "a@b.c", Subject: "s"})
	authAt := time.Date(2026, 11, 29, 12, 0, 0, 123456000, time.UTC)
	if err := s.CreateSession(ctx, domain.Session{TokenHash: "h", UserID: u.ID, ExpiresAt: time.Now().Add(time.Hour), IDToken: "eyJ",
		AuthAt: authAt, Admin: true}); err != nil {
		t.Fatal(err)
	}
	if got, err := s.GetSession(ctx, "h"); err != nil || got.IDToken != "eyJ" || !got.AuthAt.Equal(authAt) || !got.Admin {
		t.Errorf("session = %+v, %v", got, err)
	}
	if err := s.CreateSession(ctx, domain.Session{TokenHash: "local", UserID: u.ID, ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	if got, err := s.GetSession(ctx, "local"); err != nil || got.IDToken != "" || !got.AuthAt.IsZero() || got.Admin {
		t.Errorf("local session = %+v, %v", got, err)
	}
}

// LinkSubject links an account made here once: not one linked already, nor to a subject that has an account.
// DropCredentials then drops its password and passkeys.
func TestLinkSubject(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana, _ := s.CreateUser(ctx, domain.User{Email: "ana@b.c", PasswordHash: "h"})
	bo, _ := s.CreateUser(ctx, domain.User{Email: "bo@b.c", PasswordHash: "h"})
	for _, u := range []domain.User{ana, bo} {
		if _, err := s.CreatePasskey(ctx, domain.Passkey{UserID: u.ID, Name: "Phone", CredentialID: "cred-" + u.ID, Credential: "{}"}); err != nil {
			t.Fatal(err)
		}
	}
	taken, _ := s.CreateUser(ctx, domain.User{Email: "eve@b.c", Issuer: idp, Subject: "sub-eve"})
	if err := s.LinkSubject(ctx, ana.ID, idp, "sub-ana", false); err != nil {
		t.Fatal(err)
	}
	if err := s.DropCredentials(ctx, ana.ID); err != nil {
		t.Fatal(err)
	}
	if got, err := s.GetUserBySubject(ctx, idp, "sub-ana"); err != nil || got.ID != ana.ID || got.PasswordHash != "" {
		t.Fatalf("linked = %+v, %v", got, err)
	}
	if keys, err := s.ListPasskeys(ctx, ana.ID); err != nil || len(keys) != 0 {
		t.Errorf("ana's passkeys = %+v, %v", keys, err)
	}
	for name, tc := range map[string]struct {
		id, subject string
		want        error
	}{
		"linked already":            {ana.ID, "sub-other", domain.ErrConflict},
		"a subject with an account": {bo.ID, taken.Subject, domain.ErrConflict},
		"an account gone":           {"nobody", "sub-x", domain.ErrNotFound},
	} {
		if err := s.LinkSubject(ctx, tc.id, idp, tc.subject, false); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, want %v", name, err, tc.want)
		}
	}
	if got, _ := s.GetUser(ctx, bo.ID); got.Subject != "" || got.Issuer != "" || got.PasswordHash != "h" {
		t.Errorf("bo linked: %+v", got)
	}
	if keys, _ := s.ListPasskeys(ctx, bo.ID); len(keys) != 1 {
		t.Errorf("bo's passkeys = %+v", keys)
	}
}
