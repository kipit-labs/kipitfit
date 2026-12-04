package push

import (
	"context"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/accounts"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

// fakeClock holds the timers the service starts, to fire them by hand.
type fakeClock struct {
	pending map[*fakeTimer]func()
}

type fakeTimer struct{ c *fakeClock }

func (t *fakeTimer) Stop() bool { _, ok := t.c.pending[t]; delete(t.c.pending, t); return ok }

func (c *fakeClock) after(_ time.Duration, f func()) stopper {
	t := &fakeTimer{c}
	c.pending[t] = f
	return t
}

func (c *fakeClock) fire() {
	for t, f := range c.pending {
		delete(c.pending, t)
		f()
	}
}

// A rest scheduled while the app is away pushes "rest over" to that one browser at its end; a new one replaces it, a
// cancel stops it.
func TestRest(t *testing.T) {
	ctx := context.Background()
	e := newEnv()
	clock := &fakeClock{pending: map[*fakeTimer]func(){}}
	e.after = clock.after
	phone, laptop := "https://web.push.apple.com/phone", "https://fcm.googleapis.com/laptop"
	_ = e.Subscribe(ctx, e.bo, sub(phone))
	_ = e.Subscribe(ctx, e.bo, sub(laptop))
	soon := time.Now().Add(90 * time.Second)

	for name, c := range map[string]struct {
		at       time.Time
		endpoint string
	}{
		"past":         {time.Now().Add(-time.Second), phone},
		"too far":      {time.Now().Add(2 * time.Hour), phone},
		"not a device": {soon, "https://fcm.googleapis.com/other"},
		"no device":    {soon, ""},
	} {
		if err := e.ScheduleRest(ctx, e.bo, c.at, c.endpoint); !domain.IsKind(err, domain.ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if len(clock.pending) != 0 {
		t.Fatal("a bad rest was scheduled")
	}

	if err := e.ScheduleRest(ctx, e.bo, soon, laptop); err != nil {
		t.Fatal(err)
	}
	if err := e.ScheduleRest(ctx, e.bo, soon.Add(15*time.Second), phone); err != nil {
		t.Fatal(err)
	}
	if len(clock.pending) != 1 {
		t.Fatalf("%d timers: the second rest didn't replace the first", len(clock.pending))
	}
	clock.fire()
	if len(e.sender.sent) != 1 || e.sender.sent[0] != (sent{phone, domain.PushMessage{Title: "Repos terminé", Body: "Série suivante !", URL: "/live", Tag: "rest"}}) {
		t.Fatalf("sent = %+v", e.sender.sent)
	}

	e.sender.sent = nil
	_ = e.ScheduleRest(ctx, e.bo, soon, phone)
	e.CancelRest(e.bo)
	e.CancelRest(e.bo) // nothing left: fine
	clock.fire()
	if len(e.sender.sent) != 0 || len(clock.pending) != 0 {
		t.Errorf("a cancelled rest rang: %+v", e.sender.sent)
	}

	// Muted: scheduled, but silent.
	e.users = fakeUsers{byID: map[string]domain.User{"bo": {Account: accounts.Account{ID: "bo"}, PushMuted: []domain.PushKind{domain.PushRest}}}}
	_ = e.ScheduleRest(ctx, e.bo, soon, phone)
	clock.fire()
	if len(e.sender.sent) != 0 {
		t.Errorf("muted rest rang: %+v", e.sender.sent)
	}
}
