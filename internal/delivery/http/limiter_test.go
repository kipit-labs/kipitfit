package http

import (
	"context"
	"fmt"
	"testing"
	"time"
)

// A limiter remembers at most maxTrackedIPs addresses: expired ones go first, then arbitrary ones.
func TestLimiterEvicts(t *testing.T) {
	l := newFailLimiter(3, time.Hour)
	ctx := context.Background()
	l.fails["old"] = []time.Time{time.Now().Add(-2 * time.Hour)}
	for i := range maxTrackedIPs + 5 {
		l.fail(ctx, fmt.Sprintf("10.0.%d.%d", i/256, i%256))
	}
	if len(l.fails) > maxTrackedIPs {
		t.Errorf("tracking %d addresses", len(l.fails))
	}
	if _, ok := l.fails["old"]; ok {
		t.Error("the expired entry stayed")
	}
}

// A good sign-in doesn't clear the address's failures: someone guessing passwords can't sign in to an account of
// their own between guesses to keep going.
func TestLimiterSurvivesSignIns(t *testing.T) {
	a := newAPI(t)
	do(a, "POST", "/api/auth/setup", `{"setupToken":"setup","email":"me@b.c","password":"correct horse"}`, "", "")
	for i := range 9 {
		if i%3 == 2 {
			if w := do(a, "POST", "/api/auth/login", `{"email":"me@b.c","password":"correct horse"}`, "", ""); w.Code != 200 {
				t.Fatalf("good sign-in %d: %d", i, w.Code)
			}
		}
		if w := do(a, "POST", "/api/auth/login", `{"email":"someone@b.c","password":"a guess"}`, "", ""); w.Code != 401 {
			t.Fatalf("guess %d: %d", i, w.Code)
		}
	}
	do(a, "POST", "/api/auth/login", `{"email":"someone@b.c","password":"a guess"}`, "", "")
	if w := do(a, "POST", "/api/auth/login", `{"email":"me@b.c","password":"correct horse"}`, "", ""); w.Code != 429 {
		t.Errorf("after 10 failures: %d %s", w.Code, w.Body)
	}
}
