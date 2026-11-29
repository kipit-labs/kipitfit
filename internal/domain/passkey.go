package domain

import (
	"context"
	"time"
)

// Passkey is a WebAuthn credential that signs its owner in without a password.
type Passkey struct {
	ID     string `json:"id"`
	UserID string `json:"-"`
	Name   string `json:"name"`
	// CredentialID is the browser's name for it, base64url.
	CredentialID string `json:"-"`
	// Credential is the verifier's record of it: public key, sign count…
	Credential string    `json:"-"`
	CreatedAt  time.Time `json:"createdAt"`
	LastUsedAt time.Time `json:"lastUsedAt,omitzero"`
}

// PasskeyRepository keeps users' passkeys.
type PasskeyRepository interface {
	ListPasskeys(ctx context.Context, userID string) ([]Passkey, error)
	// CreatePasskey fails with ErrConflict for a credential already kept.
	CreatePasskey(ctx context.Context, p Passkey) (Passkey, error)
	GetPasskeyByCredentialID(ctx context.Context, credentialID string) (Passkey, error)
	// PasskeyUsed records a sign-in with it and its updated credential.
	PasskeyUsed(ctx context.Context, id, credential string, at time.Time) error
	// DeletePasskey removes one of the user's passkeys: ErrNotFound for someone else's.
	DeletePasskey(ctx context.Context, userID, id string) error
}

// PasskeyVerifier runs the WebAuthn ceremonies for the app's address. Options go to the browser as they are; state is
// what Finish needs from Begin, which the caller keeps in between; response is the browser's answer, JSON.
type PasskeyVerifier interface {
	BeginRegistration(u User, have []Passkey) (options any, state []byte, err error)
	// FinishRegistration checks the answer and returns the new passkey's CredentialID and Credential.
	FinishRegistration(u User, have []Passkey, state, response []byte) (Passkey, error)
	BeginLogin() (options any, state []byte, err error)
	// FinishLogin checks a sign-in answer against the passkey find returns for the credential it names and the user
	// it claims, and returns that passkey with its Credential updated.
	FinishLogin(state, response []byte, find func(credentialID string) (Passkey, error)) (Passkey, error)
}
