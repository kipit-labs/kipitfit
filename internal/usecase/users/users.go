// Package users holds what kipitfit adds to the accounts module's accounts: its own profile fields and settings, and
// what an account of kipitid's world does on leaving.
package users

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/kipit-labs/kipitid/social"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

var (
	ErrInvalidLanguage   = domain.Coded(domain.ErrInvalid, "invalid_language", "language must be en or fr")
	ErrInvalidUnit       = domain.Coded(domain.ErrInvalid, "invalid_unit", "unit must be kg or lb")
	ErrProfileAtProvider = domain.Coded(domain.ErrForbidden, "profile_at_provider", "edit your profile at the sign-in provider")
)

// Service edits the signed-in user's profile and settings. Connected to kipitid, a linked account's profile (name,
// language, unit) is kipitid's: its sync is the only writer of those. Its visibility follows kipitid's or is
// kipitfit's own.
type Service struct {
	users     domain.UserRepository
	connected bool
}

func NewService(users domain.UserRepository, connected bool) *Service {
	return &Service{users: users, connected: connected}
}

// Profile is a change to the signed-in user's own settings; nil fields stay.
type Profile struct {
	Name       *string      `json:"name"`
	Language   *string      `json:"language"`
	Unit       *domain.Unit `json:"unit"`
	Visibility Choice       `json:"visibility"`
	// Plates replace the plate set; null in JSON leaves it, so the standard set can't be asked back here.
	Plates *domain.Plates `json:"plates"`
	// PushMuted replaces the notification kinds turned off.
	PushMuted *[]domain.PushKind `json:"pushMuted"`
	// SuggestOff turns the suggested weights off, or on again.
	SuggestOff *bool `json:"suggestOff"`
}

// Choice is a visibility to change to: absent, nothing changes; null, kipitid's is followed.
type Choice struct {
	Set   bool
	Value *social.Visibility
}

func (c *Choice) UnmarshalJSON(b []byte) error {
	c.Set = true
	return json.Unmarshal(b, &c.Value)
}

func (s *Service) UpdateMe(ctx context.Context, me domain.User, p Profile) (domain.User, error) {
	atKipitid, err := s.atKipitid(ctx, me.ID)
	if err != nil {
		return domain.User{}, err
	}
	if atKipitid && (p.Name != nil || p.Language != nil || p.Unit != nil) {
		return domain.User{}, ErrProfileAtProvider
	}
	if err := p.apply(&me); err != nil {
		return domain.User{}, err
	}
	if atKipitid {
		if p.Visibility.Set {
			// Following it takes one to follow: none before a sync brought kipitid's.
			if err := s.users.ChooseVisibility(ctx, me.ID, p.Visibility.Value); domain.IsKind(err, domain.ErrNotFound) {
				return domain.User{}, domain.ErrVisibility
			} else if err != nil {
				return domain.User{}, err
			}
		}
		return s.updateSettings(ctx, me)
	}
	if p.Visibility.Set {
		if p.Visibility.Value == nil {
			return domain.User{}, domain.ErrVisibility
		}
		me.Visibility = *p.Visibility.Value
	}
	return me, s.users.UpdateProfile(ctx, me)
}

func (p Profile) apply(me *domain.User) error {
	if p.Name != nil {
		me.Name = strings.TrimSpace(*p.Name)
		if utf8.RuneCountInString(me.Name) > accounts.MaxName {
			return accounts.ErrNameTooLong
		}
	}
	if p.Language != nil {
		if l := *p.Language; l != "" && l != "en" && l != "fr" {
			return ErrInvalidLanguage
		}
		me.Language = *p.Language
	}
	if p.Unit != nil {
		if *p.Unit != domain.UnitKg && *p.Unit != domain.UnitLb {
			return ErrInvalidUnit
		}
		me.Unit = *p.Unit
	}
	if v := p.Visibility.Value; v != nil && !v.Valid() {
		return domain.ErrVisibility
	}
	if p.Plates != nil {
		plates, err := p.Plates.Tidy()
		if err != nil {
			return err
		}
		me.Plates = &plates
	}
	if p.PushMuted != nil {
		muted := slices.Clone(*p.PushMuted)
		for _, k := range muted {
			if !slices.Contains(domain.PushKinds, k) {
				return domain.ErrPushKind
			}
		}
		slices.Sort(muted)
		me.PushMuted = slices.Compact(muted)
	}
	if p.SuggestOff != nil {
		me.SuggestOff = *p.SuggestOff
	}
	return nil
}

// atKipitid is whether user id's profile is kipitid's: connected, and linked to it.
func (s *Service) atKipitid(ctx context.Context, id string) (bool, error) {
	if !s.connected {
		return false, nil
	}
	ids, err := s.users.ListIdentities(ctx, id)
	// One kept from a kipitid the app left links no one.
	return slices.ContainsFunc(ids, func(i accounts.ExternalIdentity) bool {
		return !accounts.IsLeftIssuer(i.Issuer)
	}), err
}

// updateSettings saves kipitfit's own settings on a fresh copy of the user: the sync stays the only writer of
// kipitid's fields.
func (s *Service) updateSettings(ctx context.Context, me domain.User) (domain.User, error) {
	fresh, err := s.users.GetUser(ctx, me.ID)
	if err != nil {
		return domain.User{}, err
	}
	fresh.Plates, fresh.PushMuted, fresh.SuggestOff = me.Plates, me.PushMuted, me.SuggestOff
	return fresh, s.users.UpdateSettings(ctx, fresh)
}

// Repo is the store as the accounts module's repository. Connected to kipitid, deleting an account linked to it
// leaves kipitfit instead (LeaveUser, which tells in its transaction): the person stays, as kipitid's, with their
// friendships, not on kipitfit anymore.
type Repo struct {
	domain.AccountRepository
	Connected bool
}

func (r Repo) DeleteUser(ctx context.Context, id string) error {
	if r.Connected {
		return r.LeaveUser(ctx, id)
	}
	return r.AccountRepository.DeleteUser(ctx, id)
}
