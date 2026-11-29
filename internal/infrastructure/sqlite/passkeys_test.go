package sqlite

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

// Passkeys are kept per user, found by credential, updated on use, deleted by their owner only, and go with the account.
func TestPasskeys(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana, _ := s.CreateUser(ctx, domain.User{Email: "ana@b.c", PasswordHash: "h"})
	bo, _ := s.CreateUser(ctx, domain.User{Email: "bo@b.c", PasswordHash: "h"})
	p, err := s.CreatePasskey(ctx, domain.Passkey{UserID: ana.ID, Name: "iPhone", CredentialID: "cred1", Credential: `{"a":1}`})
	if err != nil || p.ID == "" || p.CreatedAt.IsZero() {
		t.Fatalf("create = %+v, %v", p, err)
	}
	if _, err := s.CreatePasskey(ctx, domain.Passkey{UserID: bo.ID, Name: "x", CredentialID: "cred1", Credential: "{}"}); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("same credential twice: %v", err)
	}
	_, _ = s.CreatePasskey(ctx, domain.Passkey{UserID: ana.ID, Name: "Mac", CredentialID: "cred2", Credential: "{}"})

	at := time.Now().UTC().Truncate(time.Second)
	if err := s.PasskeyUsed(ctx, p.ID, `{"a":2}`, at); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetPasskeyByCredentialID(ctx, "cred1")
	if err != nil || got.ID != p.ID || got.UserID != ana.ID || got.Credential != `{"a":2}` || !got.LastUsedAt.Equal(at) {
		t.Fatalf("by credential = %+v, %v", got, err)
	}
	if _, err := s.GetPasskeyByCredentialID(ctx, "nope"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("unknown: %v", err)
	}
	if list, err := s.ListPasskeys(ctx, ana.ID); err != nil || len(list) != 2 || list[0].Name != "iPhone" {
		t.Errorf("list = %+v, %v", list, err)
	}

	if err := s.DeletePasskey(ctx, bo.ID, p.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("Bo deletes Ana's: %v", err)
	}
	if err := s.DeletePasskey(ctx, ana.ID, p.ID); err != nil {
		t.Fatal(err)
	}
	_ = s.DeleteUser(ctx, ana.ID)
	if list, _ := s.ListPasskeys(ctx, ana.ID); len(list) != 0 {
		t.Errorf("left with the account: %+v", list)
	}
}
