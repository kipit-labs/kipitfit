package auth

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

const (
	ceremonyTTL       = 5 * time.Minute
	maxCeremonies     = 10_000
	maxPasskeyNameLen = 60
)

var (
	ErrPasskeysOff    = domain.Coded(domain.ErrInvalid, "passkeys_off", "passkeys need the app at a host name (KIPITFIT_APP_URL), not an IP address")
	ErrPasskeyExpired = domain.Coded(domain.ErrInvalid, "passkey_expired", "the passkey prompt expired: try again")
	ErrPasskeyRefused = domain.Coded(domain.ErrInvalid, "passkey_refused", "the browser's passkey was refused")
	ErrPasskeyUnknown = domain.Coded(domain.ErrUnauthorized, "passkey_unknown", "unknown or invalid passkey")
	ErrPasskeyName    = domain.Coded(domain.ErrInvalid, "passkey_name_invalid", fmt.Sprintf("give the passkey a name, up to %d characters", maxPasskeyNameLen))
)

func init() { ErrPasskeyName.Params = map[string]any{"max": maxPasskeyNameLen} }

// PasskeyPrompt starts a ceremony: the browser passes Options to navigator.credentials, and its answer comes back
// with Ceremony.
type PasskeyPrompt struct {
	Ceremony string `json:"ceremony"`
	Options  any    `json:"options"`
}

// ceremony is a passkey registration (userID set) or sign-in between its two steps.
type ceremony struct {
	state   []byte
	userID  string
	expires time.Time
}

// ceremonies are kept in memory: one process, and a restart only cancels the prompts open then.
type ceremonies struct {
	mu   sync.Mutex
	now  func() time.Time
	open map[string]ceremony
}

func (c *ceremonies) put(state []byte, userID string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	if len(c.open) >= maxCeremonies { // expired first, then arbitrary ones: a flood of prompts can't grow the map forever
		for id, x := range c.open {
			if !now.Before(x.expires) {
				delete(c.open, id)
			}
		}
		for id := range c.open {
			if len(c.open) < maxCeremonies {
				break
			}
			delete(c.open, id)
		}
	}
	id := randomToken(16)
	c.open[id] = ceremony{state: state, userID: userID, expires: now.Add(ceremonyTTL)}
	return id
}

// take returns and ends the ceremony id, if it is still open.
func (c *ceremonies) take(id string) (ceremony, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	x, ok := c.open[id]
	delete(c.open, id)
	return x, ok && c.now().Before(x.expires)
}

func (s *Service) Passkeys(ctx context.Context, me domain.User) ([]domain.Passkey, error) {
	if me.Subject != "" {
		return nil, ErrPasskeysAtProvider
	}
	return s.passkeys.ListPasskeys(ctx, me.ID)
}

// PasskeysOn is whether passkeys work at the app's URL, whatever local login says.
func (s *Service) PasskeysOn() bool { return s.verifier != nil }

// BeginPasskey starts adding a passkey to me's account, once me typed the password again: a stolen session alone
// can't add a way back in.
func (s *Service) BeginPasskey(ctx context.Context, me domain.User, password string) (PasskeyPrompt, error) {
	if me.Subject != "" {
		return PasskeyPrompt{}, ErrPasskeysAtProvider
	}
	if s.verifier == nil {
		return PasskeyPrompt{}, ErrPasskeysOff
	}
	if err := s.CheckPassword(me, password); err != nil {
		return PasskeyPrompt{}, err
	}
	have, err := s.passkeys.ListPasskeys(ctx, me.ID)
	if err != nil {
		return PasskeyPrompt{}, err
	}
	opts, state, err := s.verifier.BeginRegistration(me, have)
	if err != nil {
		return PasskeyPrompt{}, err
	}
	return PasskeyPrompt{Ceremony: s.ceremonies.put(state, me.ID), Options: opts}, nil
}

// FinishPasskey keeps the passkey the browser made for the ceremony, under name.
func (s *Service) FinishPasskey(ctx context.Context, me domain.User, ceremonyID, name string, response []byte) (domain.Passkey, error) {
	if me.Subject != "" {
		return domain.Passkey{}, ErrPasskeysAtProvider
	}
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > maxPasskeyNameLen {
		return domain.Passkey{}, ErrPasskeyName
	}
	c, ok := s.ceremonies.take(ceremonyID)
	if !ok || c.userID != me.ID || s.verifier == nil {
		return domain.Passkey{}, ErrPasskeyExpired
	}
	have, err := s.passkeys.ListPasskeys(ctx, me.ID)
	if err != nil {
		return domain.Passkey{}, err
	}
	p, err := s.verifier.FinishRegistration(me, have, c.state, response)
	if err != nil {
		s.log.Info("passkey refused", "err", err)
		return domain.Passkey{}, ErrPasskeyRefused
	}
	p.UserID, p.Name = me.ID, name
	return s.passkeys.CreatePasskey(ctx, p)
}

func (s *Service) DeletePasskey(ctx context.Context, me domain.User, id string) error {
	if me.Subject != "" {
		return ErrPasskeysAtProvider
	}
	return s.passkeys.DeletePasskey(ctx, me.ID, id)
}

// BeginPasskeyLogin starts a sign-in without an email: the browser offers the passkeys it holds for the app.
func (s *Service) BeginPasskeyLogin(context.Context) (PasskeyPrompt, error) {
	if s.oidc.LocalOff {
		return PasskeyPrompt{}, ErrLocalLoginOff
	}
	return s.beginPasskeyLogin()
}

func (s *Service) beginPasskeyLogin() (PasskeyPrompt, error) {
	if s.verifier == nil {
		return PasskeyPrompt{}, ErrPasskeysOff
	}
	opts, state, err := s.verifier.BeginLogin()
	if err != nil {
		return PasskeyPrompt{}, err
	}
	return PasskeyPrompt{Ceremony: s.ceremonies.put(state, ""), Options: opts}, nil
}

// FinishPasskeyLogin signs in the passkey's owner and returns a new session token.
func (s *Service) FinishPasskeyLogin(ctx context.Context, ceremonyID string, response []byte) (domain.User, string, error) {
	if s.oidc.LocalOff {
		return domain.User{}, "", ErrLocalLoginOff
	}
	p, err := s.passkeyOwner(ctx, ceremonyID, response)
	if err != nil {
		return domain.User{}, "", err
	}
	if u, err := s.users.GetUser(ctx, p.UserID); err != nil {
		return domain.User{}, "", err
	} else if u.Subject != "" { // linked to the provider since: its passkeys are there now
		return domain.User{}, "", ErrPasskeyUnknown
	}
	return s.SignInAs(ctx, p.UserID)
}

// passkeyOwner checks the browser's answer to the sign-in prompt ceremonyID, and returns its passkey, marked used.
func (s *Service) passkeyOwner(ctx context.Context, ceremonyID string, response []byte) (domain.Passkey, error) {
	c, ok := s.ceremonies.take(ceremonyID)
	if !ok || c.userID != "" || s.verifier == nil {
		return domain.Passkey{}, ErrPasskeyUnknown
	}
	var lookup error // the store failing, not the passkey
	p, err := s.verifier.FinishLogin(c.state, response, func(credentialID string) (domain.Passkey, error) {
		p, err := s.passkeys.GetPasskeyByCredentialID(ctx, credentialID)
		if err != nil && !errors.Is(err, domain.ErrNotFound) {
			lookup = err
		}
		return p, err
	})
	if lookup != nil {
		return domain.Passkey{}, lookup
	}
	if err != nil {
		s.log.Info("passkey sign-in refused", "err", err)
		return domain.Passkey{}, ErrPasskeyUnknown
	}
	return p, s.passkeys.PasskeyUsed(ctx, p.ID, p.Credential, time.Now())
}
