package domain

import (
	"context"
	"slices"
	"time"

	"github.com/kipit-labs/kipitid/social"
)

type Unit string

const (
	UnitKg Unit = "kg"
	UnitLb Unit = "lb"
)

type User struct {
	ID           string `json:"id"`
	Email        string `json:"email"`
	Name         string `json:"name"`
	PasswordHash string `json:"-"`
	// Subject is who the user is at the OpenID Connect provider; "" for an account made here. The app shows such an
	// account the provider's way to manage passkeys and to confirm deleting it.
	Subject string `json:"subject,omitempty"`
	// Issuer is the provider's that Subject is unique at; "" for an account made here.
	Issuer  string `json:"-"`
	IsAdmin bool   `json:"isAdmin"`
	// Language is "en", "fr", or "" until picked.
	Language   string            `json:"language"`
	Unit       Unit              `json:"unit"`
	Visibility social.Visibility `json:"visibility"`
	// Plates are the bar and plates the user owns, nil for the standard set of their unit.
	Plates *Plates `json:"plates"`
	// PushMuted are the notification kinds the user turned off.
	PushMuted []PushKind `json:"pushMuted"`
	CreatedAt time.Time  `json:"createdAt"`
	// LinkOwed is an account of the provider's that kipitid hasn't settled yet: linked here, its friendships aren't
	// kipitid's yet; made while the provider wasn't kipitid, its profile is still its own. kipitid's sync never
	// widens who sees its workouts meanwhile.
	LinkOwed bool `json:"-"`
	// SessionsRevokedAt is kipitid's last sign-out everywhere of the user, zero for none: a sign-in it made before
	// starts no session. Banned is kipitid's ban: no sign-in starts one, and the sessions from before hold no more.
	SessionsRevokedAt time.Time `json:"-"`
	Banned            bool      `json:"-"`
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

type Session struct {
	TokenHash string
	UserID    string
	CreatedAt time.Time
	ExpiresAt time.Time
	// UserAgent is the browser's, as last seen; "" until the session is used.
	UserAgent string
	// LastSeenAt is when it was last used, give or take a few minutes; zero until then.
	LastSeenAt time.Time
	// IDToken is the provider's, for a session signed in there: signing out sends it back. "" for any other.
	IDToken string
	// SID is the provider's session it was signed in from (the ID token's sid): signing out of that one ends this
	// one. "" for any other, and when the provider didn't say.
	SID string
	// AuthAt is when the provider last checked who signed in, for a session signed in there; zero for any other.
	AuthAt time.Time
	// Admin is what the provider said at this sign-in, for a session signed in there: such an account is admin only in
	// its sessions that say so. False for any other.
	Admin bool
}

type Invite struct {
	ID        string     `json:"id"`
	TokenHash string     `json:"-"`
	Email     string     `json:"email"`
	CreatedBy string     `json:"createdBy"`
	CreatedAt time.Time  `json:"createdAt"`
	ExpiresAt time.Time  `json:"expiresAt"`
	UsedAt    *time.Time `json:"usedAt,omitempty"`
}

// PasswordReset is an emailed link that sets a new password, once.
type PasswordReset struct {
	TokenHash string
	UserID    string
	ExpiresAt time.Time
}

// UserRepository keeps accounts, their sessions and the invites to join.
type UserRepository interface {
	// CountUsers counts the accounts on kipitfit: not the people of kipitid who haven't signed in here.
	CountUsers(ctx context.Context) (int, error)
	CreateUser(ctx context.Context, u User) (User, error)
	GetUser(ctx context.Context, id string) (User, error)
	GetUserByEmail(ctx context.Context, email string) (User, error)
	GetUserBySubject(ctx context.Context, issuer, subject string) (User, error)
	// UpdateUser saves u's name, language, unit, visibility, plates and muted notifications.
	UpdateUser(ctx context.Context, u User) error
	// UpdateSettings saves u's plates and muted notifications only: kipitfit's own settings, beside the fields a
	// linked account's kipitid sync writes.
	UpdateSettings(ctx context.Context, u User) error
	// ListUsers returns every account, by name, the people of kipitid not on kipitfit yet included.
	ListUsers(ctx context.Context) ([]User, error)
	SetAdmin(ctx context.Context, id string, admin bool) error
	// LinkSubject links an account made here to subject at issuer, in place of the person kipitid's sync made for
	// subject if they never signed in here: their friendships and profile move onto the account. kipitid says the
	// provider is kipitid, whose visibility becomes the account's: when it is wider, or not known yet, the workouts
	// that followed the account's keep it. The account owes kipitid its friendships (LinkOwed). ErrConflict if it is
	// linked already or subject has an account.
	LinkSubject(ctx context.Context, id, issuer, subject string, kipitid bool) error
	// OwedLinks are the accounts of issuer kipitid hasn't settled yet (LinkOwed).
	OwedLinks(ctx context.Context, issuer string) ([]User, error)
	// SettleLink records that kipitid took the account's friendships, and its profile reached the account.
	SettleLink(ctx context.Context, id string) error
	// DropCredentials removes a linked account's password and passkeys: the provider signs it in from now on.
	DropCredentials(ctx context.Context, id string) error
	// JoinUser gives a person of kipitid, signing in here for the first time, their email. ErrConflict if another
	// account has it or they joined already.
	JoinUser(ctx context.Context, id, email string) error
	// LeaveUser deletes everything of the user's as DeleteUser does, but what kipitid owns: their user stays, not on
	// kipitfit anymore, with their name, settings kipitid holds and friendships.
	LeaveUser(ctx context.Context, id string) error
	// NotJoinedConnections are the ids of the user's friends and requests not on kipitfit yet.
	NotJoinedConnections(ctx context.Context, userID string) ([]string, error)
	// DeleteUser removes the account and everything of it: sessions, exercises, routines, workouts, friendships,
	// kudos, comments, measurements, push subscriptions.
	DeleteUser(ctx context.Context, id string) error

	CreateSession(ctx context.Context, s Session) error
	// GetSession returns ErrNotFound for unknown or expired sessions.
	GetSession(ctx context.Context, tokenHash string) (Session, error)
	DeleteSession(ctx context.Context, tokenHash string) error
	// ListSessions returns a user's unexpired sessions, the last used first.
	ListSessions(ctx context.Context, userID string) ([]Session, error)
	// TouchSession records a use of the session at at, and its browser unless userAgent is "".
	TouchSession(ctx context.Context, tokenHash, userAgent string, at time.Time) error
	// DeleteUserSession ends one of the user's sessions; someone else's is left alone.
	DeleteUserSession(ctx context.Context, userID, tokenHash string) error
	// DeleteOtherSessions ends all the user's sessions but keep.
	DeleteOtherSessions(ctx context.Context, userID, keep string) error
	SetPassword(ctx context.Context, userID, hash string) error
	// CreatePasswordReset replaces the user's earlier reset links.
	CreatePasswordReset(ctx context.Context, r PasswordReset) error
	// TakePasswordReset ends a reset link and returns whose it was: ErrNotFound when unknown or expired.
	TakePasswordReset(ctx context.Context, tokenHash string) (userID string, err error)
	DeleteExpiredSessions(ctx context.Context) error

	CreateInvite(ctx context.Context, i Invite) (Invite, error)
	// ListInvites returns the unused, unexpired invites, newest first.
	ListInvites(ctx context.Context) ([]Invite, error)
	// AcceptInvite marks the invite used and creates u with its email, in one
	// transaction; ErrNotFound for unknown, used or expired invites.
	AcceptInvite(ctx context.Context, tokenHash string, u User) (User, error)
	DeleteInvite(ctx context.Context, id string) error
}

// PasswordHasher hashes passwords for storage and checks them.
type PasswordHasher interface {
	Hash(password string) (string, error)
	// Compare returns an error unless password is the one hash was made from.
	Compare(hash, password string) error
}
