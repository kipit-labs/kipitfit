package domain

import (
	"context"
	"slices"
	"time"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/kipit-labs/kipitid/social"
)

type Unit string

const (
	UnitKg Unit = "kg"
	UnitLb Unit = "lb"
)

// VisibilityFrom is whose choice an account's visibility is.
type VisibilityFrom string

const (
	// FromKipitid follows kipitid's.
	FromKipitid VisibilityFrom = "kipitid"
	// FromLink is the account's own, kept when it was linked: kipitid's applies when stricter, never when wider.
	FromLink VisibilityFrom = "link"
	// FromApp was picked here once linked: kipitid doesn't change it.
	FromApp VisibilityFrom = "app"
)

// User is an account (the accounts module's part) with kipitfit's own settings. It goes to its owner and to admins
// whole: private fields are `json:"-"`.
type User struct {
	accounts.Account
	Unit       Unit              `json:"unit"`
	Visibility social.Visibility `json:"visibility"`
	// KipitidVisibility is the last one kipitid's sync brought, "" before the first since the account was linked;
	// for one made by a sign-in at kipitid ahead of the sync, the default until then.
	KipitidVisibility social.Visibility `json:"kipitidVisibility,omitempty"`
	VisibilityFrom    VisibilityFrom    `json:"visibilityFrom"`
	// Picture is the version of their picture at kipitid, "" without one.
	Picture string `json:"picture,omitempty"`
	// AvatarID is their id at kipitid, which their generated avatar is drawn from, "" when they aren't kipitid's. Never
	// another provider's subject: other people see it, and it may be an email.
	AvatarID string `json:"avatarId,omitempty"`
	// Plates are the bar and plates the user owns, nil for the standard set of their unit.
	Plates *Plates `json:"plates"`
	// PushMuted are the notification kinds the user turned off.
	PushMuted []PushKind `json:"pushMuted"`
	// SuggestOff is whether the live workout leaves the next weight unsaid.
	SuggestOff bool `json:"suggestOff"`
	// SessionsRevokedAt is kipitid's last sign-out everywhere of the user, nil for none: a sign-in it made before
	// starts no session. KipitidBanned is kipitid's ban: no sign-in starts one, and the sessions from before hold no
	// more. Both come from kipitid's sync.
	SessionsRevokedAt *time.Time `json:"-"`
	KipitidBanned     bool       `json:"-"`
}

// Joined tells whether the user signed in to kipitfit: connected to kipitid, every person of its world has a user
// here, with no email until they sign in ("not on kipitfit yet").
func (u User) Joined() bool { return u.Email != "" }

// Muted tells whether the user turned notifications of kind k off.
func (u User) Muted(k PushKind) bool { return slices.Contains(u.PushMuted, k) }

// Plates are a bar's weight and the plate sizes on hand, in grams, heaviest
// first; any number of each size.
type Plates struct {
	BarG    int   `json:"barG"`
	PlatesG []int `json:"platesG"`
}

// Bounds of a plate set: a 100 kg bar, 20 sizes of at most 100 kg.
const (
	MaxBarG       = 100_000
	MaxPlateSizes = 20
	MaxPlateG     = 100_000
)

var ErrPlates = Coded(ErrInvalid, "plates_invalid", "a bar of 0 to 100 kg and 1 to 20 plate sizes of at most 100 kg")

// Tidy checks p and sorts its sizes heaviest first, without repeats.
func (p Plates) Tidy() (Plates, error) {
	if p.BarG < 0 || p.BarG > MaxBarG || len(p.PlatesG) == 0 || len(p.PlatesG) > MaxPlateSizes {
		return Plates{}, ErrPlates
	}
	sizes := slices.Clone(p.PlatesG)
	for _, g := range sizes {
		if g <= 0 || g > MaxPlateG {
			return Plates{}, ErrPlates
		}
	}
	slices.Sort(sizes)
	slices.Reverse(sizes)
	return Plates{BarG: p.BarG, PlatesG: slices.Compact(sizes)}, nil
}

// UserRepository keeps what is kipitfit's own of the accounts; the rest is the accounts module's Repo.
type UserRepository interface {
	GetUser(ctx context.Context, id string) (User, error)
	// UpdateProfile saves u's name, language, unit, visibility and the settings UpdateSettings saves.
	UpdateProfile(ctx context.Context, u User) error
	// UpdateSettings saves u's plates, muted notifications and whether weights are suggested only: kipitfit's own settings, beside the fields a
	// linked account's kipitid sync writes.
	UpdateSettings(ctx context.Context, u User) error
	// ChooseVisibility saves who sees the workouts of an account linked to kipitid, nil to follow kipitid's;
	// ErrNotFound for nil before a sync brought it.
	ChooseVisibility(ctx context.Context, id string, v *social.Visibility) error
	// ListIdentities are the user's identities at the sign-in provider.
	ListIdentities(ctx context.Context, userID string) ([]accounts.ExternalIdentity, error)
	// LeaveUser deletes everything of the user's as deleting the account does, but what kipitid owns: their user
	// stays, not on kipitfit anymore, with their name, settings kipitid holds, identity and friendships. An account
	// with no identity is deleted. ErrConflict for the last admin, as DeleteUser.
	LeaveUser(ctx context.Context, id string) error
}

// AccountRepository is the store whole: the accounts module's Repo and kipitfit's own of the accounts.
type AccountRepository interface {
	accounts.Repo[User]
	UserRepository
}
