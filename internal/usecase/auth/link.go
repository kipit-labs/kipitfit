package auth

import (
	"context"
	"errors"
	"fmt"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

var (
	// ErrLinkRequired is a first sign-in at the provider with the email of an account made here: emails there aren't
	// verified, so the account links only once its password or passkey proves it is the person's.
	ErrLinkRequired = domain.Coded(domain.ErrConflict, "link_required", "an account made here has this email: link it first")
	ErrLinkExpired  = domain.Coded(domain.ErrInvalid, "link_expired", "this sign-in can no longer be linked: sign in again")
)

// LinkOIDC links the account made here with id's email to the provider once password is its own, and signs it in as
// the provider's from then on.
func (s *Service) LinkOIDC(ctx context.Context, id Identity, password string) (domain.User, string, error) {
	u, err := s.linkable(ctx, id)
	if err != nil {
		return domain.User{}, "", err
	}
	if s.hasher.Compare(u.PasswordHash, password) != nil {
		return domain.User{}, "", ErrWrongCredentials
	}
	return s.link(ctx, u, id, "password")
}

// BeginPasskeyLink starts the passkey prompt that links an account, with local login off too: it signs no one in
// by itself.
func (s *Service) BeginPasskeyLink(context.Context) (PasskeyPrompt, error) {
	return s.beginPasskeyLogin()
}

// LinkOIDCPasskey links like LinkOIDC, with one of the account's passkeys instead of its password.
func (s *Service) LinkOIDCPasskey(ctx context.Context, id Identity, ceremonyID string, response []byte) (domain.User, string, error) {
	u, err := s.linkable(ctx, id)
	if err != nil {
		return domain.User{}, "", err
	}
	p, err := s.passkeyOwner(ctx, ceremonyID, response)
	if err != nil {
		return domain.User{}, "", err
	}
	if p.UserID != u.ID {
		return domain.User{}, "", ErrPasskeyUnknown
	}
	return s.link(ctx, u, id, "passkey")
}

// linkable is the account made here with id's email, still not linked.
func (s *Service) linkable(ctx context.Context, id Identity) (domain.User, error) {
	email, err := normalizeEmail(id.Email)
	if id.Subject == "" || err != nil {
		return domain.User{}, ErrOIDCEmailMissing
	}
	u, err := s.users.GetUserByEmail(ctx, email)
	if errors.Is(err, domain.ErrNotFound) || err == nil && u.Subject != "" {
		return domain.User{}, ErrLinkExpired
	}
	return u, err
}

func (s *Service) link(ctx context.Context, u domain.User, id Identity, by string) (domain.User, string, error) {
	err := s.users.LinkSubject(ctx, u.ID, s.oidc.Provider, id.Subject)
	if errors.Is(err, domain.ErrConflict) || errors.Is(err, domain.ErrNotFound) { // linked or gone meanwhile
		return domain.User{}, "", ErrLinkExpired
	}
	if err != nil {
		return domain.User{}, "", err
	}
	if s.oidc.Kipitid != nil {
		// kipitid must hold the account's friendships, or nobody could remove them: no link without them.
		if err := s.finishLink(ctx, u.ID); err != nil {
			s.log.Warn("kipitid didn't take the friendships of an account linking: not linked", "user", u.ID, "err", err)
			if err := s.users.UnlinkSubject(ctx, u.ID); err != nil {
				return domain.User{}, "", err
			}
			return domain.User{}, "", domain.ErrKipitid
		}
	}
	if err := s.users.DropCredentials(ctx, u.ID); err != nil {
		return domain.User{}, "", err
	}
	// Whoever else had the password is out: the provider signs the account in from now on.
	if err := s.users.DeleteOtherSessions(ctx, u.ID, ""); err != nil {
		return domain.User{}, "", err
	}
	s.log.Info("account linked to the sign-in provider", "user", u.ID, "issuer", s.oidc.Provider, "subject", id.Subject, "by", by)
	u.Issuer, u.Subject, u.PasswordHash = s.oidc.Provider, id.Subject, ""
	return s.startOIDCSession(ctx, u, id)
}

// finishLink sends kipitid the profile of the account id just linked, then its friendships, and settles the link.
// The profile goes first: kipitid's sync writes kipitid's back here, and the account's own visibility (stricter of
// the two since the link) must not widen.
func (s *Service) finishLink(ctx context.Context, id string) error {
	u, err := s.users.GetUser(ctx, id)
	if err != nil {
		return err
	}
	change := domain.ProfileChange{Name: &u.Name, Language: &u.Language, Unit: &u.Unit, Visibility: &u.Visibility}
	if err := s.oidc.Kipitid.UpdateProfile(ctx, id, change); err != nil {
		return err
	}
	if err := s.oidc.Kipitid.Linked(ctx, id); err != nil {
		return err
	}
	return s.users.SettleLink(ctx, id)
}

// FinishLinks finishes the links kipitid didn't take yet, such as those made before kipitfit knew kipitid, after
// a first sync brought kipitid's profiles: an account's visibility is the stricter of the two by then.
func (s *Service) FinishLinks(ctx context.Context) error {
	owed, err := s.users.OwedLinks(ctx, s.oidc.Provider)
	if err != nil {
		return err
	}
	var errs []error
	for _, u := range owed {
		if err := s.finishLink(ctx, u.ID); err != nil {
			errs = append(errs, fmt.Errorf("finishing %s's link: %w", u.ID, err))
		}
	}
	return errors.Join(errs...)
}
