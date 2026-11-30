package auth

import (
	"context"
	"errors"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/kipit-labs/kipitid/social"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

const InviteTTL = 7 * 24 * time.Hour

// Profile is a change to the signed-in user's own settings; nil fields stay.
type Profile struct {
	Name       *string            `json:"name"`
	Language   *string            `json:"language"`
	Unit       *domain.Unit       `json:"unit"`
	Visibility *social.Visibility `json:"visibility"`
	// Plates replace the plate set; null in JSON leaves it, so the standard set can't be asked back here.
	Plates *domain.Plates `json:"plates"`
	// PushMuted replaces the notification kinds turned off.
	PushMuted *[]domain.PushKind `json:"pushMuted"`
}

func (s *Service) UpdateMe(ctx context.Context, me domain.User, p Profile) (domain.User, error) {
	atKipitid := s.oidc.Kipitid != nil && me.Subject != ""
	if atKipitid && (p.Name != nil || p.Language != nil || p.Unit != nil || p.Visibility != nil) {
		return domain.User{}, ErrProfileAtProvider
	}
	if p.Name != nil {
		me.Name = strings.TrimSpace(*p.Name)
		if utf8.RuneCountInString(me.Name) > maxNameLength {
			return domain.User{}, ErrNameTooLong
		}
	}
	if p.Language != nil {
		if l := *p.Language; l != "" && l != "en" && l != "fr" {
			return domain.User{}, ErrInvalidLanguage
		}
		me.Language = *p.Language
	}
	if p.Unit != nil {
		if *p.Unit != domain.UnitKg && *p.Unit != domain.UnitLb {
			return domain.User{}, ErrInvalidUnit
		}
		me.Unit = *p.Unit
	}
	if p.Visibility != nil {
		if !p.Visibility.Valid() {
			return domain.User{}, domain.ErrVisibility
		}
		me.Visibility = *p.Visibility
	}
	if p.Plates != nil {
		plates, err := p.Plates.Tidy()
		if err != nil {
			return domain.User{}, err
		}
		me.Plates = &plates
	}
	if p.PushMuted != nil {
		muted := slices.Clone(*p.PushMuted)
		for _, k := range muted {
			if !slices.Contains(domain.PushKinds, k) {
				return domain.User{}, domain.ErrPushKind
			}
		}
		slices.Sort(muted)
		me.PushMuted = slices.Compact(muted)
	}
	if atKipitid {
		return s.updateSettings(ctx, me)
	}
	return me, s.users.UpdateUser(ctx, me)
}

// updateSettings saves kipitfit's own settings on a fresh copy of the user: the sync stays the only writer of
// kipitid's fields.
func (s *Service) updateSettings(ctx context.Context, me domain.User) (domain.User, error) {
	fresh, err := s.users.GetUser(ctx, me.ID)
	if err != nil {
		return domain.User{}, err
	}
	fresh.Plates, fresh.PushMuted = me.Plates, me.PushMuted
	return fresh, s.users.UpdateSettings(ctx, fresh)
}

// InviteLink is a new invite with the link to hand to the person; the link
// can't be shown again (only its hash is stored).
type InviteLink struct {
	domain.Invite
	Link string `json:"link"`
	// Emailed is whether the invite went out by email; else the admin shares the link.
	Emailed bool `json:"emailed"`
}

func (s *Service) CreateInvite(ctx context.Context, me domain.User, email string) (InviteLink, error) {
	if !me.IsAdmin {
		return InviteLink{}, ErrNotAdmin
	}
	if s.oidc.LocalOff { // people join at the provider
		return InviteLink{}, ErrLocalLoginOff
	}
	email, err := normalizeEmail(email)
	if err != nil {
		return InviteLink{}, err
	}
	if _, err := s.users.GetUserByEmail(ctx, email); err == nil {
		return InviteLink{}, ErrEmailTaken
	} else if !errors.Is(err, domain.ErrNotFound) {
		return InviteLink{}, err
	}
	token := randomToken(32)
	i, err := s.users.CreateInvite(ctx, domain.Invite{
		TokenHash: hashToken(token),
		Email:     email,
		CreatedBy: me.ID,
		ExpiresAt: time.Now().Add(InviteTTL),
	})
	if err != nil {
		return InviteLink{}, err
	}
	link := s.appURL + "/invite?token=" + url.QueryEscape(token)
	return InviteLink{Invite: i, Link: link, Emailed: s.send(ctx, inviteMail(me, email, link))}, nil
}

func (s *Service) ListInvites(ctx context.Context, me domain.User) ([]domain.Invite, error) {
	if !me.IsAdmin {
		return nil, ErrNotAdmin
	}
	return s.users.ListInvites(ctx)
}

func (s *Service) DeleteInvite(ctx context.Context, me domain.User, id string) error {
	if !me.IsAdmin {
		return ErrNotAdmin
	}
	return s.users.DeleteInvite(ctx, id)
}

// AcceptInvite creates the invited account and returns it with a session token.
func (s *Service) AcceptInvite(ctx context.Context, token, name, password string) (domain.User, string, error) {
	if s.oidc.LocalOff {
		return domain.User{}, "", ErrLocalLoginOff
	}
	u, err := s.newUser("", name, password)
	if err != nil {
		return domain.User{}, "", err
	}
	u, err = s.users.AcceptInvite(ctx, hashToken(token), u)
	switch {
	case errors.Is(err, domain.ErrNotFound):
		return domain.User{}, "", ErrInvalidInvite
	case errors.Is(err, domain.ErrConflict): // the email got an account since
		return domain.User{}, "", ErrEmailTaken
	case err != nil:
		return domain.User{}, "", err
	}
	session, err := s.newSession(ctx, u.ID)
	return u, session, err
}
