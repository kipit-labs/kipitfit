package main

import (
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/kipit-labs/kipitfit/internal/ids"
)

func subscribe(t *testing.T, c *client, endpoint string) {
	t.Helper()
	want(t, "subscribe "+endpoint, c.do("PUT", "/api/push/subscription", map[string]any{
		"name": "Phone", "endpoint": endpoint, "keys": map[string]string{"p256dh": "BHfIbkedHn47s1CV319c69Z74GWJ-uuIGSAxJVysVVsf2hv4TlAxw9YDqGaPmOHyOgf7GFxR0ZuagoyIKJgAmL0", "auth": "AAECAwQFBgcICQoLDA0ODw"},
	}, nil), http.StatusNoContent)
}

func titles(ps []pushed) []string {
	out := make([]string, len(ps))
	for i, p := range ps {
		out[i] = p.endpoint + " " + p.Title
	}
	slices.Sort(out)
	return out
}

// Bo turns notifications on, in French: a friend request, kudos and a comment on his workout reach his browsers in
// his language, his own doing doesn't; a kind he mutes stops, a browser gone from its push service is forgotten.
func TestJourneyPush(t *testing.T) {
	app := newTestApp(t, nil)
	admin := app.setUp(t)
	ana := app.join(t, admin, "ana@kipitfit.test", "Ana")
	bo := app.join(t, admin, "bo@kipitfit.test", "Bo")
	var anaMe, boMe user
	ana.do("GET", "/api/me", nil, &anaMe)
	bo.do("GET", "/api/me", nil, &boMe)
	want(t, "Bo in French", bo.do("PATCH", "/api/me", map[string]any{"language": "fr"}, nil), http.StatusOK)

	var keys struct{ PublicKey string }
	want(t, "the key to subscribe with", bo.do("GET", "/api/push", nil, &keys), http.StatusOK)
	if keys.PublicKey == "" {
		t.Fatal("no public key")
	}
	phone, laptop := "https://web.push.apple.com/bo-phone", "https://fcm.googleapis.com/fcm/send/bo-laptop"
	subscribe(t, bo, phone)
	subscribe(t, bo, laptop)

	want(t, "Ana asks", ana.do("PUT", "/api/social/friends/"+boMe.ID, nil, nil), http.StatusOK)
	if got := titles(app.sentPushes()); !slices.Equal(got, []string{laptop + " Ana vous demande en ami", phone + " Ana vous demande en ami"}) {
		t.Fatalf("friend request pushes = %v", got)
	}
	want(t, "Bo accepts", bo.do("PUT", "/api/social/friends/"+anaMe.ID, nil, nil), http.StatusOK)
	if got := app.sentPushes(); len(got) != 0 {
		t.Errorf("Ana has no browser, yet: %v", got)
	}

	squat := libraryExercise(t, bo, "Barbell Squat")
	id := ids.New()
	finish(t, bo, id, "", squat.ID, time.Date(2026, 11, 20, 18, 0, 0, 0, time.UTC), set(100000, 5))
	want(t, "kudos", ana.do("PUT", "/api/workouts/"+id+"/kudos", nil, nil), http.StatusNoContent)
	want(t, "comment", ana.do("POST", "/api/workouts/"+id+"/comments", map[string]string{"body": "Belle séance"}, nil), http.StatusCreated)
	want(t, "his own kudos", bo.do("PUT", "/api/workouts/"+id+"/kudos", nil, nil), http.StatusNoContent)
	got := app.sentPushes()
	if t1 := titles(got); !slices.Equal(t1, []string{laptop + " Ana a commenté Legs", laptop + " Ana vous félicite", phone + " Ana a commenté Legs", phone + " Ana vous félicite"}) {
		t.Fatalf("workout pushes = %v", t1)
	}
	for _, p := range got {
		if p.URL != "/workouts/"+id || (p.Tag == "comment-"+id) != (p.Body == "Belle séance") {
			t.Errorf("push %+v", p)
		}
	}

	want(t, "mute kudos", bo.do("PATCH", "/api/me", map[string]any{"pushMuted": []string{"kudos"}}, nil), http.StatusOK)
	want(t, "take back", ana.do("DELETE", "/api/workouts/"+id+"/kudos", nil, nil), http.StatusNoContent)
	want(t, "kudos again", ana.do("PUT", "/api/workouts/"+id+"/kudos", nil, nil), http.StatusNoContent)
	if got := app.sentPushes(); len(got) != 0 {
		t.Errorf("muted kudos sent: %v", titles(got))
	}

	app.pushes.mu.Lock()
	app.pushes.gone[phone] = true
	app.pushes.mu.Unlock()
	want(t, "another comment", ana.do("POST", "/api/workouts/"+id+"/comments", map[string]string{"body": "Encore"}, nil), http.StatusCreated)
	if got := titles(app.sentPushes()); !slices.Equal(got, []string{laptop + " Ana a commenté Legs"}) {
		t.Errorf("after the phone unsubscribed = %v", got)
	}
	var d struct{ Devices []struct{ Endpoint string } }
	want(t, "devices", bo.do("GET", "/api/push", nil, &d), http.StatusOK)
	if len(d.Devices) != 1 || d.Devices[0].Endpoint != laptop {
		t.Errorf("devices = %+v", d.Devices)
	}

	want(t, "turn off", bo.do("DELETE", "/api/push/subscription", map[string]string{"endpoint": laptop}, nil), http.StatusNoContent)
	want(t, "a third comment", ana.do("POST", "/api/workouts/"+id+"/comments", map[string]string{"body": "!"}, nil), http.StatusCreated)
	if got := app.sentPushes(); len(got) != 0 {
		t.Errorf("sent with no browser: %v", titles(got))
	}
}

// Bo puts the app away mid-rest: it asks for a push at the rest's end, to the phone only, which rings then.
func TestJourneyRestPush(t *testing.T) {
	app := newTestApp(t, nil)
	admin := app.setUp(t)
	bo := app.join(t, admin, "bo@kipitfit.test", "Bo")
	phone, laptop := "https://web.push.apple.com/bo-phone", "https://fcm.googleapis.com/fcm/send/bo-laptop"
	subscribe(t, bo, phone)
	subscribe(t, bo, laptop)

	want(t, "past", bo.do("PUT", "/api/push/rest", map[string]any{"endsAt": time.Now().Add(-time.Minute), "endpoint": phone}, nil),
		http.StatusBadRequest, "rest_end_invalid")
	want(t, "not his", bo.do("PUT", "/api/push/rest", map[string]any{"endsAt": time.Now().Add(time.Minute), "endpoint": "https://fcm.googleapis.com/x"}, nil),
		http.StatusBadRequest, "push_endpoint_invalid")
	want(t, "cancel none", bo.do("DELETE", "/api/push/rest", nil, nil), http.StatusNoContent)

	want(t, "a long rest", bo.do("PUT", "/api/push/rest", map[string]any{"endsAt": time.Now().Add(time.Hour - time.Minute), "endpoint": laptop}, nil), http.StatusNoContent)
	want(t, "replaced by a short one", bo.do("PUT", "/api/push/rest", map[string]any{"endsAt": time.Now().Add(100 * time.Millisecond), "endpoint": phone}, nil),
		http.StatusNoContent)
	select {
	case <-app.pushes.rang:
	case <-time.After(10 * time.Second):
		t.Fatal("the rest never rang")
	}
	if got := app.sentPushes(); len(got) != 1 || got[0].endpoint != phone || got[0].Title != "Rest over" || got[0].Tag != "rest" {
		t.Errorf("rest pushes = %+v", got)
	}
}
