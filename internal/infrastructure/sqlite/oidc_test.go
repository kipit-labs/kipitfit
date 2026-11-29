package sqlite

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

// Users are found by their provider's subject, unique per user; accounts made here have none, and any number of them.
func TestUserSubject(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	if _, err := s.CreateUser(ctx, domain.User{Email: "a@b.c", PasswordHash: "h"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateUser(ctx, domain.User{Email: "b@b.c", PasswordHash: "h"}); err != nil {
		t.Fatalf("a second account without a subject: %v", err)
	}
	ana, err := s.CreateUser(ctx, domain.User{Email: "ana@b.c", Subject: "sub-ana", IsAdmin: true})
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.GetUserBySubject(ctx, "sub-ana")
	if err != nil || got.ID != ana.ID || got.Subject != "sub-ana" || got.PasswordHash != "" || !got.IsAdmin {
		t.Fatalf("by subject = %+v, %v", got, err)
	}
	if _, err := s.GetUserBySubject(ctx, ""); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("empty subject: %v", err)
	}
	if _, err := s.CreateUser(ctx, domain.User{Email: "other@b.c", Subject: "sub-ana"}); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("subject reused: %v", err)
	}
}

// A session keeps the ID token it was signed in with, and when the provider last checked who signed in; a session
// signed in here has neither.
func TestSessionIDToken(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	u, _ := s.CreateUser(ctx, domain.User{Email: "a@b.c", Subject: "s"})
	authAt := time.Date(2026, 11, 29, 12, 0, 0, 123456000, time.UTC)
	if err := s.CreateSession(ctx, domain.Session{TokenHash: "h", UserID: u.ID, ExpiresAt: time.Now().Add(time.Hour), IDToken: "eyJ",
		AuthAt: authAt}); err != nil {
		t.Fatal(err)
	}
	if got, err := s.GetSession(ctx, "h"); err != nil || got.IDToken != "eyJ" || !got.AuthAt.Equal(authAt) {
		t.Errorf("session = %+v, %v", got, err)
	}
	if err := s.CreateSession(ctx, domain.Session{TokenHash: "local", UserID: u.ID, ExpiresAt: time.Now().Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	if got, err := s.GetSession(ctx, "local"); err != nil || got.IDToken != "" || !got.AuthAt.IsZero() {
		t.Errorf("local session = %+v, %v", got, err)
	}
}
