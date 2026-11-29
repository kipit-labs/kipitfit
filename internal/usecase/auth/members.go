package auth

import (
	"context"
	"time"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

// Member is an account as admins see it.
type Member struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Email     string    `json:"email"`
	IsAdmin   bool      `json:"isAdmin"`
	CreatedAt time.Time `json:"createdAt"`
}

// Members are every account, by name, for an admin.
func (s *Service) Members(ctx context.Context, me domain.User) ([]Member, error) {
	if !me.IsAdmin {
		return nil, ErrNotAdmin
	}
	us, err := s.users.ListUsers(ctx)
	out := make([]Member, len(us))
	for i, u := range us {
		out[i] = Member{ID: u.ID, Name: u.Name, Email: u.Email, IsAdmin: u.IsAdmin, CreatedAt: u.CreatedAt}
	}
	return out, err
}

// MakeAdmin gives member id the admin's rights: inviting, and making others admin. Someone of kipitid's world not on
// kipitfit yet isn't a member.
func (s *Service) MakeAdmin(ctx context.Context, me domain.User, id string) error {
	if !me.IsAdmin {
		return ErrNotAdmin
	}
	u, err := s.users.GetUser(ctx, id)
	if err != nil {
		return err
	}
	if !u.Joined() {
		return domain.ErrNotFound
	}
	return s.users.SetAdmin(ctx, id, true)
}

var (
	ErrWrongPassword = domain.Coded(domain.ErrInvalid, "wrong_password", "wrong password")
	ErrLastAdmin     = domain.Coded(domain.ErrConflict, "last_admin", "make someone else admin first: the others need one")
)

// DeleteMe deletes me's account and all its data (connected to kipitid, leaves kipitfit: the person stays, with
// their friendships, not on kipitfit anymore), once me gives the password, or for an account without one, right
// after signing in again at the provider (sessionToken is the session's). The only admin can't go while others
// remain: they'd have no one to invite people or make admins. Connected, kipitid's groups make a linked account's
// admins at each sign-in: kipitid names the next.
func (s *Service) DeleteMe(ctx context.Context, me domain.User, sessionToken, password string) error {
	check := s.CheckPassword(me, password)
	if me.Subject != "" { // its password, if it had one before linking, is no longer its own
		check = s.checkFresh(ctx, me, sessionToken)
	}
	if check != nil {
		return check
	}
	leaving := s.oidc.Kipitid != nil && me.Subject != ""
	if me.IsAdmin && !leaving {
		us, err := s.users.ListUsers(ctx)
		if err != nil {
			return err
		}
		admins, members := 0, 0
		for _, u := range us {
			if u.Joined() {
				members++
			}
			if u.IsAdmin && u.Joined() {
				admins++
			}
		}
		if admins == 1 && members > 1 {
			return ErrLastAdmin
		}
	}
	if leaving {
		// The account is kipitid's, which deletes it everywhere: here, the person leaves kipitfit.
		return s.users.LeaveUser(ctx, me.ID)
	}
	return s.users.DeleteUser(ctx, me.ID)
}

// NotJoined are the ids of me's friends and requests not on kipitfit yet: people of kipitid who never signed in here.
func (s *Service) NotJoined(ctx context.Context, me domain.User) ([]string, error) {
	ids, err := s.users.NotJoinedConnections(ctx, me.ID)
	if ids == nil {
		ids = []string{}
	}
	return ids, err
}
