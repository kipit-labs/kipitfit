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

// MakeAdmin gives member id the admin's rights: inviting, and making others admin.
func (s *Service) MakeAdmin(ctx context.Context, me domain.User, id string) error {
	if !me.IsAdmin {
		return ErrNotAdmin
	}
	return s.users.SetAdmin(ctx, id, true)
}

var (
	ErrWrongPassword = domain.Coded(domain.ErrInvalid, "wrong_password", "wrong password")
	ErrLastAdmin     = domain.Coded(domain.ErrConflict, "last_admin", "make someone else admin first: the others need one")
)

// DeleteMe deletes me's account and all its data, once me gives the password, or for an account without one, right
// after signing in again at the provider (sessionToken is the session's). The only admin can't go while others
// remain: they'd have no one to invite people or make admins.
func (s *Service) DeleteMe(ctx context.Context, me domain.User, sessionToken, password string) error {
	check := s.CheckPassword(me, password)
	if me.Subject != "" { // its password, if it had one before linking, is no longer its own
		check = s.checkFresh(ctx, me, sessionToken)
	}
	if check != nil {
		return check
	}
	if me.IsAdmin {
		us, err := s.users.ListUsers(ctx)
		if err != nil {
			return err
		}
		admins := 0
		for _, u := range us {
			if u.IsAdmin {
				admins++
			}
		}
		if admins == 1 && len(us) > 1 {
			return ErrLastAdmin
		}
	}
	return s.users.DeleteUser(ctx, me.ID)
}
