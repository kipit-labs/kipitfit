package sqlite

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

// A reset link works once and replaces the user's earlier one; an expired one doesn't work.
func TestPasswordResets(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana, _ := s.CreateUser(ctx, domain.User{Email: "ana@b.c", PasswordHash: "old"})
	later := time.Now().Add(time.Hour)
	_ = s.CreatePasswordReset(ctx, domain.PasswordReset{TokenHash: "first", UserID: ana.ID, ExpiresAt: later})
	if err := s.CreatePasswordReset(ctx, domain.PasswordReset{TokenHash: "second", UserID: ana.ID, ExpiresAt: later}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.TakePasswordReset(ctx, "first"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("the replaced link: %v", err)
	}
	if id, err := s.TakePasswordReset(ctx, "second"); err != nil || id != ana.ID {
		t.Fatalf("take = %q, %v", id, err)
	}
	if _, err := s.TakePasswordReset(ctx, "second"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("taken twice: %v", err)
	}
	_ = s.CreatePasswordReset(ctx, domain.PasswordReset{TokenHash: "old", UserID: ana.ID, ExpiresAt: time.Now().Add(-time.Minute)})
	if _, err := s.TakePasswordReset(ctx, "old"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("expired: %v", err)
	}

	if err := s.SetPassword(ctx, ana.ID, "new"); err != nil {
		t.Fatal(err)
	}
	if u, _ := s.GetUser(ctx, ana.ID); u.PasswordHash != "new" {
		t.Errorf("hash = %q", u.PasswordHash)
	}
	if err := s.SetPassword(ctx, "nobody", "x"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("unknown user: %v", err)
	}
}
