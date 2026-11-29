package passkeys

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/kipit-labs/kipitfit/internal/domain"
	"github.com/kipit-labs/kipitfit/internal/infrastructure/passkeys/passkeystest"
)

const app = "https://fit.example"

func register(t *testing.T, v *Verifier, a *passkeystest.Authenticator, u domain.User) domain.Passkey {
	t.Helper()
	opts, state, err := v.BeginRegistration(u, nil)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(opts)
	answer, err := a.Create(raw)
	if err != nil {
		t.Fatal(err)
	}
	p, err := v.FinishRegistration(u, nil, state, answer)
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	return p
}

func login(v *Verifier, a *passkeystest.Authenticator, find func(string) (domain.Passkey, error)) (domain.Passkey, error) {
	opts, state, err := v.BeginLogin()
	if err != nil {
		return domain.Passkey{}, err
	}
	raw, _ := json.Marshal(opts)
	answer, err := a.Get(raw)
	if err != nil {
		return domain.Passkey{}, err
	}
	return v.FinishLogin(state, answer, find)
}

// A passkey made at the app's address signs its owner back in, and only there.
func TestRegisterThenSignIn(t *testing.T) {
	v, err := New(app)
	if err != nil {
		t.Fatal(err)
	}
	ana := domain.User{ID: "ana", Email: "ana@b.c", Name: "Ana"}
	a := passkeystest.New(app)
	p := register(t, v, a, ana)
	if p.CredentialID == "" || p.Credential == "" || p.UserID != "ana" {
		t.Fatalf("passkey = %+v", p)
	}
	p.ID = "p1"
	find := func(id string) (domain.Passkey, error) {
		if id != p.CredentialID {
			return domain.Passkey{}, domain.ErrNotFound
		}
		return p, nil
	}
	got, err := login(v, a, find)
	if err != nil || got.ID != "p1" || got.Credential == p.Credential {
		t.Fatalf("sign in = %+v, %v (the sign count should move)", got, err)
	}

	// The same passkey claimed for another account, or answered from another site, is refused.
	if _, err := login(v, a, func(string) (domain.Passkey, error) { q := p; q.UserID = "bo"; return q, nil }); !errors.Is(err, errOtherUser) {
		t.Errorf("someone else's: %v", err)
	}
	if _, err := login(v, a, func(string) (domain.Passkey, error) { return domain.Passkey{}, domain.ErrNotFound }); err == nil {
		t.Error("an unknown passkey signed in")
	}
	a.Origin = "https://evil.example"
	if _, err := login(v, a, find); err == nil {
		t.Error("an answer from another site signed in")
	}
}

func TestNeedsAHostName(t *testing.T) {
	if _, err := New("http://192.168.1.5:9090"); err == nil {
		t.Error("an IP address made a verifier")
	}
	if _, err := New("http://localhost:9090"); err != nil {
		t.Errorf("localhost: %v", err)
	}
}

// A garbled answer, an answer to another ceremony, or a broken stored passkey are refused, not kept.
func TestRegistrationRefused(t *testing.T) {
	v, _ := New(app)
	ana := domain.User{ID: "ana", Email: "ana@b.c"}
	_, state, _ := v.BeginRegistration(ana, nil)
	if _, err := v.FinishRegistration(ana, nil, state, []byte(`{"id":"x"}`)); err == nil {
		t.Error("a garbled answer was kept")
	}
	opts, _, _ := v.BeginRegistration(ana, nil)
	raw, _ := json.Marshal(opts)
	answer, _ := passkeystest.New(app).Create(raw)
	if _, err := v.FinishRegistration(ana, nil, state, answer); err == nil {
		t.Error("an answer to another ceremony was kept")
	}
	broken := []domain.Passkey{{ID: "p1", Credential: "not json"}}
	if _, _, err := v.BeginRegistration(ana, broken); err == nil {
		t.Error("a broken stored passkey went unnoticed")
	}
}
