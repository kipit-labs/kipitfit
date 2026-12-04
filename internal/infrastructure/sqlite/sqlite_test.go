package sqlite

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/social"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

const idp = "https://id.example.com"

func newStore(t *testing.T) *Store {
	t.Helper()
	s, err := Open(context.Background(), filepath.Join(t.TempDir(), "kipitfit.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return s
}

// account makes an account here, with a password.
func account(t *testing.T, s *Store, email, name string) domain.User {
	t.Helper()
	u, err := s.CreateUser(context.Background(), domain.User{Account: accounts.Account{Email: email, Name: name, PasswordHash: "h"}})
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// linked makes an account linked to subject at idp, with no password.
func linked(t *testing.T, s *Store, email, name, subject string) domain.User {
	t.Helper()
	ctx := context.Background()
	u, err := s.CreateUser(ctx, domain.User{Account: accounts.Account{Email: email, Name: name}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.LinkIdentity(ctx, accounts.ExternalIdentity{UserID: u.ID, Issuer: idp, Subject: subject}); err != nil {
		t.Fatal(err)
	}
	return u
}

// session starts a session of userID with token hash, kipitid's session sid, made at created.
func session(t *testing.T, s *Store, hash, userID, sid string, created time.Time) {
	t.Helper()
	err := s.CreateSession(context.Background(), accounts.Session{ID: hash, TokenHash: hash, UserID: userID, SID: sid,
		CreatedAt: created, LastUsedAt: created, ExpiresAt: time.Now().Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
}

// kipitfit's own settings on the accounts.
func TestUsers(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	u := account(t, s, "a@b.c", "A")
	if u.ID == "" || u.Unit != domain.UnitKg || u.Visibility != social.VisibilityFriends || u.CreatedAt.IsZero() {
		t.Fatalf("created user = %+v, want id, kg, friends, created_at", u)
	}
	u.Name, u.Language, u.Unit, u.Visibility = "Al", "fr", domain.UnitLb, social.VisibilityPublic
	if err := s.UpdateProfile(ctx, u); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetUserByEmail(ctx, "a@b.c")
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "Al" || got.Language != "fr" || got.Unit != domain.UnitLb || got.Visibility != social.VisibilityPublic ||
		!got.CreatedAt.Equal(u.CreatedAt) {
		t.Fatalf("read back %+v, want %+v", got, u)
	}
	// The settings only: the rest stays as stored.
	got.Name, got.Plates, got.PushMuted = "stale", &domain.Plates{BarG: 15000, PlatesG: []int{5000}}, []domain.PushKind{domain.PushKudos}
	if err := s.UpdateSettings(ctx, got); err != nil {
		t.Fatal(err)
	}
	if saved, _ := s.GetUser(ctx, u.ID); saved.Name != "Al" || saved.Plates == nil || saved.Plates.BarG != 15000 ||
		len(saved.PushMuted) != 1 {
		t.Fatalf("settings saved %+v", saved)
	}
	if err := s.UpdateSettings(ctx, domain.User{Account: accounts.Account{ID: "nope"}}); !domain.IsKind(err, domain.ErrNotFound) {
		t.Fatalf("UpdateSettings(unknown): err = %v, want ErrNotFound", err)
	}
	if err := s.UpdateProfile(ctx, domain.User{Account: accounts.Account{ID: "nope"}}); !domain.IsKind(err, domain.ErrNotFound) {
		t.Fatalf("UpdateProfile(unknown): err = %v, want ErrNotFound", err)
	}
}

// The people of kipitid who never signed in here are no accounts: not counted, not listed.
func TestUsersLeaveOutPeople(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	account(t, s, "a@b.c", "A")
	if err := s.People(idp).UpsertUser(ctx, client.User{Subject: "sub-p", Name: "P"}); err != nil {
		t.Fatal(err)
	}
	if n, err := s.CountUsers(ctx); err != nil || n != 1 {
		t.Errorf("CountUsers = %d, %v", n, err)
	}
	if list, err := s.ListUsers(ctx); err != nil || len(list) != 1 || list[0].Email != "a@b.c" {
		t.Errorf("ListUsers = %+v, %v", list, err)
	}
}
