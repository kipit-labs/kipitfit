package auth

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

type fixture struct {
	s       *Service
	ana, bo domain.User
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	c, _ := newService(t)
	ana := newAdmin(t, c)
	return fixture{s: c, ana: ana, bo: join(t, c, ana, "bo@b.c", "Bo")}
}

// Ana adds a passkey with her password, signs in with it, and deletes it; Bo can't touch it.
func TestAddSignInDelete(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	if _, err := f.s.BeginPasskey(ctx, f.ana, "wrong"); !errors.Is(err, ErrWrongPassword) {
		t.Fatalf("wrong password: %v", err)
	}
	c, err := f.s.BeginPasskey(ctx, f.ana, pw)
	if err != nil || c.Ceremony == "" || c.Options == nil {
		t.Fatalf("begin = %+v, %v", c, err)
	}
	if _, err := f.s.FinishPasskey(ctx, f.ana, c.Ceremony, " ", []byte("ok")); !errors.Is(err, ErrPasskeyName) {
		t.Errorf("no name: %v", err)
	}
	if _, err := f.s.FinishPasskey(ctx, f.bo, c.Ceremony, "Bo's", []byte("ok")); !errors.Is(err, ErrPasskeyExpired) {
		t.Errorf("Bo finishes Ana's: %v", err)
	}
	c, _ = f.s.BeginPasskey(ctx, f.ana, pw)
	if _, err := f.s.FinishPasskey(ctx, f.ana, c.Ceremony, "iPhone", []byte("bad")); !errors.Is(err, ErrPasskeyRefused) {
		t.Errorf("a refused answer: %v", err)
	}
	c, _ = f.s.BeginPasskey(ctx, f.ana, pw)
	p, err := f.s.FinishPasskey(ctx, f.ana, c.Ceremony, " iPhone ", []byte("ok"))
	if err != nil || p.Name != "iPhone" || p.ID == "" {
		t.Fatalf("finish = %+v, %v", p, err)
	}
	if _, err := f.s.FinishPasskey(ctx, f.ana, c.Ceremony, "again", []byte("ok")); !errors.Is(err, ErrPasskeyExpired) {
		t.Errorf("a ceremony used twice: %v", err)
	}

	l, err := f.s.BeginPasskeyLogin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	u, token, err := f.s.FinishPasskeyLogin(ctx, l.Ceremony, []byte(p.CredentialID))
	if err != nil || u.ID != f.ana.ID || token == "" {
		t.Fatalf("sign in = %+v %q, %v", u, token, err)
	}
	if got, err := f.s.Authenticate(ctx, token, ""); err != nil || got.ID != f.ana.ID {
		t.Errorf("the session: %+v, %v", got, err)
	}
	list, _ := f.s.Passkeys(ctx, f.ana)
	if len(list) != 1 || list[0].LastUsedAt.IsZero() {
		t.Errorf("after use: %+v", list)
	}
	l, _ = f.s.BeginPasskeyLogin(ctx)
	if _, _, err := f.s.FinishPasskeyLogin(ctx, l.Ceremony, []byte("unknown")); !errors.Is(err, ErrPasskeyUnknown) {
		t.Errorf("unknown passkey: %v", err)
	}
	if _, _, err := f.s.FinishPasskeyLogin(ctx, "nope", []byte(p.CredentialID)); !errors.Is(err, ErrPasskeyUnknown) {
		t.Errorf("no ceremony: %v", err)
	}

	if err := f.s.DeletePasskey(ctx, f.bo, p.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("Bo deletes it: %v", err)
	}
	if err := f.s.DeletePasskey(ctx, f.ana, p.ID); err != nil {
		t.Fatal(err)
	}
	if list, _ := f.s.Passkeys(ctx, f.ana); len(list) != 0 {
		t.Errorf("left: %+v", list)
	}
}

// Without a verifier (the app at an IP address), passkeys are off and say so.
func TestOff(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	s := f.s
	s.verifier = nil
	if st, _ := s.AuthState(ctx, ""); st.Passkeys {
		t.Error("on without a verifier")
	}
	if _, err := s.BeginPasskeyLogin(ctx); !errors.Is(err, ErrPasskeysOff) {
		t.Errorf("login: %v", err)
	}
	if _, err := s.BeginPasskey(ctx, f.ana, pw); !errors.Is(err, ErrPasskeysOff) {
		t.Errorf("register: %v", err)
	}
}

// Ceremonies expire: an answer after five minutes starts over.
func TestCeremonyExpires(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	now := time.Now()
	f.s.ceremonies.now = func() time.Time { return now }
	c, _ := f.s.BeginPasskey(ctx, f.ana, pw)
	now = now.Add(ceremonyTTL + time.Second)
	if _, err := f.s.FinishPasskey(ctx, f.ana, c.Ceremony, "iPhone", []byte("ok")); !errors.Is(err, ErrPasskeyExpired) {
		t.Errorf("late answer: %v", err)
	}
}

// A flood of prompts keeps at most maxCeremonies open, dropping expired ones first.
func TestCeremoniesCapped(t *testing.T) {
	now := time.Now()
	c := ceremonies{now: func() time.Time { return now }, open: map[string]ceremony{}}
	old := c.put(nil, "")
	now = now.Add(ceremonyTTL)
	for range maxCeremonies + 10 {
		c.put(nil, "")
	}
	if len(c.open) != maxCeremonies {
		t.Errorf("open = %d", len(c.open))
	}
	if _, ok := c.open[old]; ok {
		t.Error("the expired one stayed")
	}
}
