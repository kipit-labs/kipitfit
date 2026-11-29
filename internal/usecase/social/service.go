// Package social keeps friendships and decides who sees whose workouts.
package social

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/kipit-labs/kipitfit/internal/domain"
	"github.com/kipit-labs/kipitfit/internal/usecase/push"
)

var ErrSelfFriend = domain.Coded(domain.ErrInvalid, "self_friend", "you can't befriend yourself")

// Service keeps friendships. A viewer id of "" is someone signed out.
type Service struct {
	users   domain.UserRepository
	friends domain.FriendshipRepository
	push    *push.Service
}

func NewService(users domain.UserRepository, friends domain.FriendshipRepository, p *push.Service) *Service {
	return &Service{users: users, friends: friends, push: p}
}

// Profile is a user as a viewer sees them. CanView is whether their workouts
// show by default (a workout's own visibility can still hide or show it).
type Profile struct {
	User       domain.Person     `json:"user"`
	Visibility domain.Visibility `json:"visibility"`
	Relation   domain.Relation   `json:"relation"`
	CanView    bool              `json:"canView"`
}

func (s *Service) Profile(ctx context.Context, me domain.User, id string) (Profile, error) {
	u, levels, err := s.Visible(ctx, me.ID, id)
	if err != nil {
		return Profile{}, err
	}
	rel, err := s.relation(ctx, me.ID, id)
	if err != nil {
		return Profile{}, err
	}
	return Profile{User: u.Person(), Visibility: u.Visibility, Relation: rel, CanView: slices.Contains(levels, u.Visibility)}, nil
}

// Visible returns the owner and the visibilities of their workouts viewer
// may see: all of their own, friends' and public ones of a friend, public
// ones of anyone else.
func (s *Service) Visible(ctx context.Context, viewerID, ownerID string) (domain.User, []domain.Visibility, error) {
	owner, err := s.users.GetUser(ctx, ownerID)
	if err != nil {
		return domain.User{}, nil, err
	}
	rel, err := s.relation(ctx, viewerID, ownerID)
	switch {
	case err != nil:
		return domain.User{}, nil, err
	case rel == domain.RelationSelf:
		return owner, domain.Visibilities, nil
	case rel == domain.RelationFriends:
		return owner, []domain.Visibility{domain.VisibilityFriends, domain.VisibilityPublic}, nil
	}
	return owner, []domain.Visibility{domain.VisibilityPublic}, nil
}

// Connections are the viewer's friends and pending requests, by name.
type Connections struct {
	Friends  []domain.Person `json:"friends"`
	Incoming []domain.Person `json:"incoming"`
	Outgoing []domain.Person `json:"outgoing"`
}

func (s *Service) Connections(ctx context.Context, me domain.User) (Connections, error) {
	cs, err := s.friends.ListConnections(ctx, me.ID)
	if err != nil {
		return Connections{}, err
	}
	out := Connections{Friends: []domain.Person{}, Incoming: []domain.Person{}, Outgoing: []domain.Person{}}
	for _, c := range cs {
		switch c.Relation {
		case domain.RelationFriends:
			out.Friends = append(out.Friends, c.User)
		case domain.RelationIncoming:
			out.Incoming = append(out.Incoming, c.User)
		case domain.RelationOutgoing:
			out.Outgoing = append(out.Outgoing, c.User)
		}
	}
	return out, nil
}

// AddFriend sends a friend request, or accepts the one the other user sent.
func (s *Service) AddFriend(ctx context.Context, me domain.User, id string) (domain.Relation, error) {
	if id == me.ID {
		return "", ErrSelfFriend
	}
	if _, err := s.users.GetUser(ctx, id); err != nil {
		return "", err
	}
	f, err := s.friends.GetFriendship(ctx, me.ID, id)
	if errors.Is(err, domain.ErrNotFound) {
		err = s.friends.CreateFriendship(ctx, domain.Friendship{RequesterID: me.ID, AddresseeID: id, CreatedAt: time.Now()})
		if errors.Is(err, domain.ErrConflict) {
			// The other side asked at the same time: act on their request.
			return s.AddFriend(ctx, me, id)
		}
		if err != nil {
			return "", err
		}
		s.push.FriendRequest(ctx, me, id)
		return domain.RelationOutgoing, nil
	}
	if err != nil {
		return "", err
	}
	if f.RelationFor(me.ID) == domain.RelationIncoming {
		if err := s.friends.AcceptFriendship(ctx, id, me.ID); err != nil {
			return "", err
		}
		s.push.FriendAccepted(ctx, me, id)
		return domain.RelationFriends, nil
	}
	return f.RelationFor(me.ID), nil
}

// RemoveFriend unfriends, cancels a sent request or declines a received one.
func (s *Service) RemoveFriend(ctx context.Context, me domain.User, id string) error {
	return s.friends.DeleteFriendship(ctx, me.ID, id)
}

func (s *Service) relation(ctx context.Context, viewerID, otherID string) (domain.Relation, error) {
	switch viewerID {
	case otherID:
		return domain.RelationSelf, nil
	case "":
		return domain.RelationNone, nil
	}
	f, err := s.friends.GetFriendship(ctx, viewerID, otherID)
	if errors.Is(err, domain.ErrNotFound) {
		return domain.RelationNone, nil
	}
	if err != nil {
		return "", err
	}
	return f.RelationFor(viewerID), nil
}
