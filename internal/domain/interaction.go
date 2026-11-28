package domain

import (
	"context"
	"time"
)

// MaxComment bounds a comment, in characters.
const MaxComment = 1000

// Comment is a message left on a workout.
type Comment struct {
	ID        string    `json:"id"`
	WorkoutID string    `json:"-"`
	UserID    string    `json:"-"`
	Author    Person    `json:"author"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"createdAt"`
}

// Interactions sums up the kudos and comments on a workout for one viewer.
type Interactions struct {
	Kudos    int  `json:"kudos"`
	Comments int  `json:"comments"`
	Kudoed   bool `json:"kudoed"` // the viewer gave kudos
}

type InteractionRepository interface {
	// Interactions returns the kudos and comments on each workout, as viewer
	// sees them; a workout with none is left out.
	Interactions(ctx context.Context, viewerID string, workoutIDs []string) (map[string]Interactions, error)
	// AddKudos is a no-op when the user already gave kudos.
	AddKudos(ctx context.Context, workoutID, userID string) error
	// RemoveKudos is a no-op when the user gave none.
	RemoveKudos(ctx context.Context, workoutID, userID string) error
	// ListComments returns a workout's comments with their authors, oldest first.
	ListComments(ctx context.Context, workoutID string) ([]Comment, error)
	// CreateComment sets c's id and time and returns it with its author.
	CreateComment(ctx context.Context, c Comment) (Comment, error)
	// GetComment returns ErrNotFound unless the comment is on that workout.
	GetComment(ctx context.Context, workoutID, id string) (Comment, error)
	DeleteComment(ctx context.Context, id string) error
}
