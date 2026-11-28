package domain

import (
	"context"
	"slices"
	"time"
)

// Visibility is who sees a user's workouts, or one workout's.
type Visibility string

const (
	VisibilityPrivate Visibility = "private"
	VisibilityFriends Visibility = "friends"
	VisibilityPublic  Visibility = "public"
)

// Visibilities is every visibility: what a user sees of their own workouts.
var Visibilities = []Visibility{VisibilityPrivate, VisibilityFriends, VisibilityPublic}

var ErrVisibility = Coded(ErrInvalid, "visibility_invalid", "visibility is private, friends or public")

func (v Visibility) Valid() bool { return slices.Contains(Visibilities, v) }

// Relation is how a user relates to another, from the viewer's side.
type Relation string

const (
	RelationNone     Relation = "none"
	RelationSelf     Relation = "self"
	RelationFriends  Relation = "friends"
	RelationOutgoing Relation = "outgoing" // the viewer sent a pending request
	RelationIncoming Relation = "incoming" // the viewer received a pending request
)

// Friendship is a request from Requester to Addressee, accepted or not.
type Friendship struct {
	RequesterID string
	AddresseeID string
	Accepted    bool
	CreatedAt   time.Time
}

// RelationFor returns the friendship as seen by viewer.
func (f Friendship) RelationFor(viewer string) Relation {
	switch {
	case f.Accepted:
		return RelationFriends
	case f.RequesterID == viewer:
		return RelationOutgoing
	default:
		return RelationIncoming
	}
}

// Person is what other users see of an account: never its email.
type Person struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (u User) Person() Person { return Person{ID: u.ID, Name: u.Name} }

// Connection is another user linked to the viewer by a friendship.
type Connection struct {
	User     Person
	Relation Relation
	Since    time.Time
}

type FriendshipRepository interface {
	// GetFriendship returns the friendship between a and b in either
	// direction; ErrNotFound when there is none.
	GetFriendship(ctx context.Context, a, b string) (Friendship, error)
	// CreateFriendship fails with ErrConflict when the pair has one.
	CreateFriendship(ctx context.Context, f Friendship) error
	AcceptFriendship(ctx context.Context, requesterID, addresseeID string) error
	// DeleteFriendship removes the friendship between a and b in either
	// direction; ErrNotFound when there is none.
	DeleteFriendship(ctx context.Context, a, b string) error
	// ListConnections returns the user's friends and pending requests, by name.
	ListConnections(ctx context.Context, userID string) ([]Connection, error)
}
