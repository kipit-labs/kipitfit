package http

import (
	"encoding/json"
	"net/http"
	"testing"
)

// A browser subscribes for pushes, shows among its owner's devices only, and unsubscribes.
func TestPushAPI(t *testing.T) {
	a := newAPI(t)
	admin, friend := twoSessions(t, a)

	devices := func(cookie string) (out struct {
		PublicKey string
		Devices   []struct{ Name, Endpoint string }
	}) {
		w := do(a, "GET", "/api/push", "", cookie, "")
		if w.Code != http.StatusOK {
			t.Fatalf("devices: %d %s", w.Code, w.Body)
		}
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return out
	}
	if d := devices(admin); d.PublicKey != "BPublicKey" || d.Devices == nil || len(d.Devices) != 0 {
		t.Errorf("none yet: %+v", d)
	}
	// As browsers send it: PushSubscription.toJSON() and a name.
	sub := `{"name":"Safari on iOS","endpoint":"https://web.push.apple.com/abc","expirationTime":null,"keys":{"p256dh":"BHfIbkedHn47s1CV319c69Z74GWJ-uuIGSAxJVysVVsf2hv4TlAxw9YDqGaPmOHyOgf7GFxR0ZuagoyIKJgAmL0","auth":"AAECAwQFBgcICQoLDA0ODw"}}`
	if w := do(a, "PUT", "/api/push/subscription", sub, admin, ""); w.Code != http.StatusNoContent {
		t.Fatalf("subscribe: %d %s", w.Code, w.Body)
	}
	for body, want := range map[string]string{
		`{"endpoint":"https://evil.example/x","keys":{"p256dh":"k","auth":"a"}}`:             "push_endpoint_invalid",
		`{"endpoint":"https://fcm.googleapis.com/x","keys":{"p256dh":"BNcR","auth":"tBHI"}}`: "push_endpoint_invalid",
		`{"endpoint":"https://fcm.googleapis.com/x"}`:                                        "push_endpoint_invalid",
		`{"endpoint":1}`: "invalid_body",
	} {
		if w := do(a, "PUT", "/api/push/subscription", body, admin, ""); w.Code != http.StatusBadRequest || code(t, w) != want {
			t.Errorf("%s: %d %s", body, w.Code, w.Body)
		}
	}
	if d := devices(admin); len(d.Devices) != 1 || d.Devices[0].Name != "Safari on iOS" {
		t.Errorf("subscribed: %+v", d)
	}
	if d := devices(friend); len(d.Devices) != 0 {
		t.Errorf("someone else's devices: %+v", d)
	}
	gone := `{"endpoint":"https://web.push.apple.com/abc"}`
	if w := do(a, "DELETE", "/api/push/subscription", gone, friend, ""); w.Code != http.StatusNoContent || len(devices(admin).Devices) != 1 {
		t.Errorf("friend unsubscribed admin's browser: %d", w.Code)
	}
	if w := do(a, "DELETE", "/api/push/subscription", gone, admin, ""); w.Code != http.StatusNoContent || len(devices(admin).Devices) != 0 {
		t.Errorf("unsubscribe: %d %s", w.Code, w.Body)
	}

	// Muted kinds are part of the profile.
	w := do(a, "PATCH", "/api/me", `{"pushMuted":["kudos","kudos","rest"]}`, admin, "")
	var me struct{ PushMuted []string }
	if _ = json.Unmarshal(w.Body.Bytes(), &me); w.Code != http.StatusOK || len(me.PushMuted) != 2 || me.PushMuted[0] != "kudos" {
		t.Errorf("mute: %d %s", w.Code, w.Body)
	}
	if w := do(a, "PATCH", "/api/me", `{"pushMuted":["spam"]}`, admin, ""); w.Code != http.StatusBadRequest || code(t, w) != "push_kind_invalid" {
		t.Errorf("unknown kind: %d %s", w.Code, w.Body)
	}
}
