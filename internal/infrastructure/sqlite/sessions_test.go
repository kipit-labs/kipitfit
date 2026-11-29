package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

// Sessions list newest-used first, are touched, and are deleted one at a time or all but one, each user's only.
func TestSessionsList(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana, _ := s.CreateUser(ctx, domain.User{Email: "ana@b.c", PasswordHash: "h"})
	bo, _ := s.CreateUser(ctx, domain.User{Email: "bo@b.c", PasswordHash: "h"})
	later := time.Now().Add(time.Hour)
	for _, h := range []string{"a1", "a2", "a3"} {
		if err := s.CreateSession(ctx, domain.Session{TokenHash: h, UserID: ana.ID, ExpiresAt: later}); err != nil {
			t.Fatal(err)
		}
	}
	_ = s.CreateSession(ctx, domain.Session{TokenHash: "b1", UserID: bo.ID, ExpiresAt: later})
	_ = s.CreateSession(ctx, domain.Session{TokenHash: "old", UserID: ana.ID, ExpiresAt: time.Now().Add(-time.Hour)})

	at := time.Now().Add(24 * time.Hour).UTC().Truncate(time.Second) // after a1 was made
	if err := s.TouchSession(ctx, "a2", "Mozilla/5.0 (iPhone)", at); err != nil {
		t.Fatal(err)
	}
	if err := s.TouchSession(ctx, "a3", "", at.Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetSession(ctx, "a2")
	if err != nil || got.UserAgent != "Mozilla/5.0 (iPhone)" || !got.LastSeenAt.Equal(at) {
		t.Fatalf("touched = %+v, %v", got, err)
	}
	list, err := s.ListSessions(ctx, ana.ID)
	if err != nil || len(list) != 3 || list[0].TokenHash != "a2" || list[1].TokenHash != "a3" || list[2].TokenHash != "a1" {
		t.Fatalf("list = %+v, %v", list, err)
	}

	if err := s.DeleteUserSession(ctx, bo.ID, "a1"); err != nil {
		t.Fatal(err)
	}
	if list, _ := s.ListSessions(ctx, ana.ID); len(list) != 3 {
		t.Error("Bo deleted Ana's session")
	}
	_ = s.DeleteUserSession(ctx, ana.ID, "a1")
	if err := s.DeleteOtherSessions(ctx, ana.ID, "a2"); err != nil {
		t.Fatal(err)
	}
	if list, _ := s.ListSessions(ctx, ana.ID); len(list) != 1 || list[0].TokenHash != "a2" {
		t.Errorf("after signing out the others: %+v", list)
	}
	if _, err := s.GetSession(ctx, "b1"); err != nil {
		t.Errorf("Bo's session went too: %v", err)
	}
}
