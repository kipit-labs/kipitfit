package sqlite

import (
	"context"
	"testing"

	"github.com/kipit-labs/kipitid/accounts"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

// A browser's subscription is per user and moves to whoever subscribes it next; settings round-trip.
func TestPushSubscriptions(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana, _ := s.CreateUser(ctx, domain.User{Account: accounts.Account{Email: "ana@b.c", Name: "Ana", PasswordHash: "h"}})
	bo, _ := s.CreateUser(ctx, domain.User{Account: accounts.Account{Email: "bo@b.c", Name: "Bo", PasswordHash: "h"}})
	phone := domain.PushSubscription{UserID: ana.ID, Name: "Safari on iOS", Endpoint: "https://web.push.apple.com/a", P256dh: "k", Auth: "s"}
	if _, err := s.SavePushSubscription(ctx, phone); err != nil {
		t.Fatal(err)
	}
	laptop := domain.PushSubscription{UserID: ana.ID, Name: "Chrome on Linux", Endpoint: "https://fcm.googleapis.com/b", P256dh: "k2", Auth: "s2"}
	_, _ = s.SavePushSubscription(ctx, laptop)
	got, err := s.ListPushSubscriptions(ctx, ana.ID)
	if err != nil || len(got) != 2 || got[0].Endpoint != phone.Endpoint || got[0].P256dh != "k" || got[0].CreatedAt.IsZero() {
		t.Fatalf("list = %+v, %v", got, err)
	}
	// Bo signs in on Ana's phone.
	phone.UserID, phone.Auth = bo.ID, "s3"
	if _, err := s.SavePushSubscription(ctx, phone); err != nil {
		t.Fatal(err)
	}
	if a, _ := s.ListPushSubscriptions(ctx, ana.ID); len(a) != 1 {
		t.Errorf("Ana's after the move = %+v", a)
	}
	if b, _ := s.ListPushSubscriptions(ctx, bo.ID); len(b) != 1 || b[0].Auth != "s3" {
		t.Errorf("Bo's = %+v", b)
	}
	// Only the owner unsubscribes; a gone endpoint goes whoever has it.
	_ = s.DeletePushSubscription(ctx, ana.ID, phone.Endpoint)
	if b, _ := s.ListPushSubscriptions(ctx, bo.ID); len(b) != 1 {
		t.Error("Ana unsubscribed Bo")
	}
	_ = s.DeletePushEndpoint(ctx, phone.Endpoint)
	if b, _ := s.ListPushSubscriptions(ctx, bo.ID); len(b) != 0 {
		t.Errorf("gone endpoint kept: %+v", b)
	}

	if v, err := s.Setting(ctx, "webpush"); err != nil || v != "" {
		t.Errorf("unset = %q, %v", v, err)
	}
	_ = s.SetSetting(ctx, "webpush", "a")
	_ = s.SetSetting(ctx, "webpush", "b")
	if v, _ := s.Setting(ctx, "webpush"); v != "b" {
		t.Errorf("setting = %q", v)
	}

	// Muted kinds are saved with the user.
	ana.PushMuted = []domain.PushKind{domain.PushKudos}
	if err := s.UpdateProfile(ctx, ana); err != nil {
		t.Fatal(err)
	}
	if u, _ := s.GetUser(ctx, ana.ID); !u.Muted(domain.PushKudos) || u.Muted(domain.PushRest) {
		t.Errorf("muted = %v", u.PushMuted)
	}
}
