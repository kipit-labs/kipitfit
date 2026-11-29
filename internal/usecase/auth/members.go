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
