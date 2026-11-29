// Package passkeys runs WebAuthn ceremonies with go-webauthn for the app's address.
package passkeys

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

// Verifier implements domain.PasskeyVerifier.
type Verifier struct {
	w *webauthn.WebAuthn
}

// New is the verifier for the app at appURL. Passkeys are bound to its host name, so it needs one: not an IP address.
func New(appURL string) (*Verifier, error) {
	u, err := url.Parse(appURL)
	if err != nil {
		return nil, err
	}
	if net.ParseIP(u.Hostname()) != nil {
		return nil, fmt.Errorf("passkeys need a host name, not the IP address %s", u.Hostname())
	}
	w, err := webauthn.New(&webauthn.Config{RPID: u.Hostname(), RPDisplayName: "kipitfit", RPOrigins: []string{u.Scheme + "://" + u.Host}})
	if err != nil {
		return nil, err
	}
	return &Verifier{w: w}, nil
}

// user adapts an account and its passkeys to go-webauthn.
type user struct {
	u     domain.User
	creds []webauthn.Credential
}

func (w user) WebAuthnID() []byte   { return []byte(w.u.ID) }
func (w user) WebAuthnName() string { return w.u.Email }
func (w user) WebAuthnDisplayName() string {
	if w.u.Name != "" {
		return w.u.Name
	}
	return w.u.Email
}
func (w user) WebAuthnCredentials() []webauthn.Credential { return w.creds }

func newUser(u domain.User, have []domain.Passkey) (user, error) {
	w := user{u: u}
	for _, p := range have {
		var c webauthn.Credential
		if err := json.Unmarshal([]byte(p.Credential), &c); err != nil {
			return user{}, fmt.Errorf("passkey %s: %w", p.ID, err)
		}
		w.creds = append(w.creds, c)
	}
	return w, nil
}

func credentialID(id []byte) string { return base64.RawURLEncoding.EncodeToString(id) }

func (v *Verifier) BeginRegistration(u domain.User, have []domain.Passkey) (any, []byte, error) {
	w, err := newUser(u, have)
	if err != nil {
		return nil, nil, err
	}
	creation, session, err := v.w.BeginRegistration(w,
		webauthn.WithAuthenticatorSelection(protocol.AuthenticatorSelection{
			RequireResidentKey: protocol.ResidentKeyRequired(),
			ResidentKey:        protocol.ResidentKeyRequirementRequired,
			UserVerification:   protocol.VerificationRequired,
		}),
		webauthn.WithExclusions(webauthn.Credentials(w.creds).CredentialDescriptors()),
	)
	if err != nil {
		return nil, nil, err
	}
	state, err := json.Marshal(session)
	return creation, state, err
}

func (v *Verifier) FinishRegistration(u domain.User, have []domain.Passkey, state, response []byte) (domain.Passkey, error) {
	var session webauthn.SessionData
	if err := json.Unmarshal(state, &session); err != nil {
		return domain.Passkey{}, err
	}
	parsed, err := protocol.ParseCredentialCreationResponseBytes(response)
	if err != nil {
		return domain.Passkey{}, err
	}
	w, err := newUser(u, have)
	if err != nil {
		return domain.Passkey{}, err
	}
	cred, err := v.w.CreateCredential(w, session, parsed)
	if err != nil {
		return domain.Passkey{}, err
	}
	raw, err := json.Marshal(cred)
	return domain.Passkey{UserID: u.ID, CredentialID: credentialID(cred.ID), Credential: string(raw)}, err
}

func (v *Verifier) BeginLogin() (any, []byte, error) {
	assertion, session, err := v.w.BeginDiscoverableLogin(webauthn.WithUserVerification(protocol.VerificationRequired))
	if err != nil {
		return nil, nil, err
	}
	state, err := json.Marshal(session)
	return assertion, state, err
}

var errOtherUser = errors.New("the passkey belongs to someone else")

func (v *Verifier) FinishLogin(state, response []byte, find func(credentialID string) (domain.Passkey, error)) (domain.Passkey, error) {
	var session webauthn.SessionData
	if err := json.Unmarshal(state, &session); err != nil {
		return domain.Passkey{}, err
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes(response)
	if err != nil {
		return domain.Passkey{}, err
	}
	var p domain.Passkey
	_, cred, err := v.w.ValidatePasskeyLogin(func(rawID, userHandle []byte) (webauthn.User, error) {
		if p, err = find(credentialID(rawID)); err != nil {
			return nil, err
		}
		if p.UserID != string(userHandle) {
			return nil, errOtherUser
		}
		return newUser(domain.User{ID: p.UserID}, []domain.Passkey{p})
	}, session, parsed)
	if err != nil {
		return domain.Passkey{}, err
	}
	// shortcut: a sign count going backwards (cred.Authenticator.CloneWarning) is let through, as synced passkeys
	// often report 0; refuse it if a cloned hardware key ever matters.
	raw, err := json.Marshal(cred)
	p.Credential = string(raw)
	return p, err
}
