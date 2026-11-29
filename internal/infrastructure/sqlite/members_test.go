package sqlite

import (
	"context"
	"errors"
	"testing"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

func TestMembers(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	admin, _ := s.CreateUser(ctx, domain.User{Email: "admin@b.c", Name: "Zed", PasswordHash: "h", IsAdmin: true})
	bo, _ := s.CreateUser(ctx, domain.User{Email: "bo@b.c", Name: "bo", PasswordHash: "h"})
	al, _ := s.CreateUser(ctx, domain.User{Email: "al@b.c", Name: "Al", PasswordHash: "h"})

	us, err := s.ListUsers(ctx)
	if err != nil || len(us) != 3 || us[0].ID != al.ID || us[1].ID != bo.ID || us[2].ID != admin.ID {
		t.Fatalf("by name, any case: %+v, %v", us, err)
	}
	if err := s.SetAdmin(ctx, bo.ID, true); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.GetUser(ctx, bo.ID); !got.IsAdmin {
		t.Error("bo isn't admin")
	}
	if err := s.SetAdmin(ctx, "nope", true); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("unknown user: %v", err)
	}
}
