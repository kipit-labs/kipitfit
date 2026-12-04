package push

import (
	"context"
	"testing"

	"github.com/kipit-labs/kipitid/accounts"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

func sub(endpoint string) Subscription {
	var s Subscription
	s.Name, s.Endpoint, s.Keys.P256dh, s.Keys.Auth = "Safari on iOS", endpoint, testKey, testAuth
	return s
}

// The key pair is made once, kept, and handed to browsers.
func TestDevices(t *testing.T) {
	ctx := context.Background()
	e := newEnv()
	d, err := e.Devices(ctx, e.ana)
	if err != nil || d.PublicKey != "pub" || d.Devices == nil || len(d.Devices) != 0 {
		t.Fatalf("devices = %+v, %v", d, err)
	}
	if err := e.Subscribe(ctx, e.ana, sub("https://web.push.apple.com/a")); err != nil {
		t.Fatal(err)
	}
	d, _ = e.Devices(ctx, e.ana)
	if len(d.Devices) != 1 || d.Devices[0].Name != "Safari on iOS" || e.sender.keys != 1 || e.settings[vapidSetting] == "" {
		t.Errorf("devices = %+v, keys made %d times", d, e.sender.keys)
	}
	// A restart reads the kept pair.
	again := newEnv()
	again.settings[vapidSetting] = e.settings[vapidSetting]
	if d, _ := again.Devices(ctx, e.ana); d.PublicKey != "pub" || again.sender.keys != 0 {
		t.Errorf("after restart: %+v, made %d", d, again.sender.keys)
	}
}

func TestSubscribe(t *testing.T) {
	ctx := context.Background()
	e := newEnv()
	for _, bad := range []Subscription{sub("https://evil.example/x"), sub("http://fcm.googleapis.com/x"), {Endpoint: "https://fcm.googleapis.com/x"}} {
		if err := e.Subscribe(ctx, e.ana, bad); !domain.IsKind(err, domain.ErrPushEndpoint) {
			t.Errorf("%+v: %v", bad, err)
		}
	}
	long := sub("https://fcm.googleapis.com/x")
	long.Name = string(make([]rune, 300))
	if err := e.Subscribe(ctx, e.ana, long); err != nil || len([]rune(e.subs.list[0].Name)) != maxDeviceName {
		t.Errorf("long name: %v", err)
	}
	if err := e.Unsubscribe(ctx, e.bo, "https://fcm.googleapis.com/x"); err != nil || len(e.subs.list) != 1 {
		t.Error("Bo unsubscribed Ana's browser")
	}
	_ = e.Unsubscribe(ctx, e.ana, "https://fcm.googleapis.com/x")
	if len(e.subs.list) != 0 {
		t.Error("not unsubscribed")
	}
}

// Notifications go to every browser of the recipient, in their language, not to the one who acted, not when muted;
// a gone browser is forgotten, a failing one kept.
func TestNotify(t *testing.T) {
	ctx := context.Background()
	e := newEnv()
	_ = e.Subscribe(ctx, e.bo, sub("https://web.push.apple.com/phone"))
	_ = e.Subscribe(ctx, e.bo, sub("https://fcm.googleapis.com/laptop"))
	w := domain.Workout{ID: "w1", UserID: e.bo.ID, Title: "Jambes"}

	e.Kudos(ctx, e.ana, w)
	if len(e.sender.sent) != 2 || e.sender.sent[0].m != (domain.PushMessage{Title: "Ana vous félicite", Body: "Jambes", URL: "/workouts/w1", Tag: "kudos-w1"}) {
		t.Fatalf("sent = %+v", e.sender.sent)
	}
	e.sender.sent = nil
	e.Kudos(ctx, e.bo, w) // his own
	e.Comment(ctx, e.bo, w, "nice")
	if len(e.sender.sent) != 0 {
		t.Errorf("Bo notified of his own doing: %+v", e.sender.sent)
	}

	long := string(make([]rune, 500))
	e.Comment(ctx, e.ana, w, "  Belle\n  séance "+long)
	if m := e.sender.sent[0].m; m.Title != "Ana a commenté Jambes" || len([]rune(m.Body)) != maxBody || m.Tag != "comment-w1" {
		t.Errorf("comment = %+v", m)
	}
	e.sender.sent = nil
	e.FriendRequest(ctx, e.bo, e.ana.ID)
	e.FriendAccepted(ctx, e.bo, e.ana.ID)
	if len(e.sender.sent) != 0 {
		t.Error("Ana has no browser, yet was sent to")
	}
	_ = e.Subscribe(ctx, e.ana, sub("https://fcm.googleapis.com/ana"))
	e.FriendRequest(ctx, e.bo, e.ana.ID)
	e.FriendAccepted(ctx, e.bo, e.ana.ID)
	if len(e.sender.sent) != 2 || e.sender.sent[0].m.Title != "Bo wants to be friends" || e.sender.sent[1].m.Title != "Bo accepted your friend request" ||
		e.sender.sent[1].m.URL != "/users/bo" {
		t.Errorf("friend = %+v", e.sender.sent)
	}

	// Muted, gone, failing.
	e.sender.sent = nil
	muted := newEnv()
	muted.users = fakeUsers{byID: map[string]domain.User{"bo": {Account: accounts.Account{ID: "bo"}, PushMuted: []domain.PushKind{domain.PushKudos}}}}
	_ = muted.Subscribe(ctx, muted.bo, sub("https://fcm.googleapis.com/b"))
	muted.Kudos(ctx, muted.ana, w)
	muted.Comment(ctx, muted.ana, w, "x")
	if len(muted.sender.sent) != 1 || muted.sender.sent[0].m.Tag != "comment-w1" {
		t.Errorf("muted kudos sent: %+v", muted.sender.sent)
	}
	e.sender.gone["https://web.push.apple.com/phone"] = true
	e.sender.broken["https://fcm.googleapis.com/laptop"] = true
	e.Kudos(ctx, e.ana, w)
	if ds, _ := e.Devices(ctx, e.bo); len(ds.Devices) != 1 || ds.Devices[0].Endpoint != "https://fcm.googleapis.com/laptop" {
		t.Errorf("devices after gone and broken = %+v", ds.Devices)
	}
	e.Kudos(ctx, e.ana, domain.Workout{UserID: "nobody"}) // unknown user: nothing, no panic

	var none *Service
	none.Kudos(ctx, e.ana, w) // a use case built without pushes
}
