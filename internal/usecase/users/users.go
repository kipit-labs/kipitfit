// Package users holds what kipitfit adds to the accounts module's accounts: its own profile fields and settings, and
// what an account of kipitid's world does on leaving.
package users

import (
	"context"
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
// language, unit, visibility) is kipitid's: its sync is the only writer of those.
type Service struct {
	users     domain.UserRepository
	connected bool
}

func NewService(users domain.UserRepository, connected bool) *Service {
	return &Service{users: users, connected: connected}
}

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
	atKipitid, err := s.atKipitid(ctx, me.ID)
	if err != nil {
		return domain.User{}, err
	}
	if atKipitid && (p.Name != nil || p.Language != nil || p.Unit != nil || p.Visibility != nil) {
		return domain.User{}, ErrProfileAtProvider
	}
	if err := p.apply(&me); err != nil {
		return domain.User{}, err
	}
	if atKipitid {
		return s.updateSettings(ctx, me)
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
	if p.Visibility != nil {
		if !p.Visibility.Valid() {
			return domain.ErrVisibility
		}
		me.Visibility = *p.Visibility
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
	return nil
}

// atKipitid is whether user id's profile is kipitid's: connected, and linked to it.
func (s *Service) atKipitid(ctx context.Context, id string) (bool, error) {
	if !s.connected {
		return false, nil
	}
	ids, err := s.users.ListIdentities(ctx, id)
	return len(ids) > 0, err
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

// NotJoined are the ids of me's friends and requests not on kipitfit yet: people of kipitid who never signed in here.
func (s *Service) NotJoined(ctx context.Context, me domain.User) ([]string, error) {
	ids, err := s.users.NotJoinedConnections(ctx, me.ID)
	if ids == nil {
		ids = []string{}
	}
	return ids, err
}

// Repo is the store as the accounts module's repository. Connected to kipitid, deleting an account linked to it
// leaves kipitfit instead: the person stays, as kipitid's, with their friendships, not on kipitfit anymore. Its
// admins are kipitid's to name, so no last-admin rule holds them back.
type Repo struct {
	domain.AccountRepository
	Connected bool
}

func (r Repo) DeleteUser(ctx context.Context, id string) error {
	if r.Connected {
		ids, err := r.ListIdentities(ctx, id)
		if err != nil {
			return err
		}
		if len(ids) > 0 {
			return r.LeaveUser(ctx, id)
		}
	}
	return r.AccountRepository.DeleteUser(ctx, id)
}
