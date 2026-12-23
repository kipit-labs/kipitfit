package push

import (
	"context"
	"slices"
	"time"

	"github.com/kipit-labs/kipitid/social"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

// The social module's rules write through these stores, which push what was
// stored: a friend request and its acceptance, kudos and comments on a
// workout. A nil Push sends nothing.

// fresh is how old a friend request or acceptance may be when stored and still pushed. Connected to kipitid, its sync
// stores them, whichever app they were made in, a poke or at most a pull interval (5 minutes) later; a snapshot stores
// old ones again.
const fresh = 15 * time.Minute

// Friendships pushes friend requests and acceptances once stored, unless they're older than fresh.
type Friendships struct {
	social.Repo
	Push *Service
	// Links is set for kipitid's sync: while an account owes kipitid its link, its friendships come back from their
	// import as if just made, and aren't news.
	Links interface {
		OwedLinks(ctx context.Context) ([]string, error)
	}
}

// news is whether what happened at at between a and b is worth a push: never with a block between them, as a request
// from someone the addressee blocked is stored for its sender alone to see.
func (f Friendships) news(ctx context.Context, at time.Time, a, b string) bool {
	if time.Since(at) >= fresh {
		return false
	}
	if ab, ba, err := f.BlocksBetween(ctx, a, b); err != nil || ab || ba {
		return false
	}
	if f.Links == nil {
		return true
	}
	owed, err := f.Links.OwedLinks(ctx)
	return err != nil || !slices.Contains(owed, a) && !slices.Contains(owed, b)
}

func (f Friendships) CreateFriendship(ctx context.Context, fr social.Friendship) error {
	if err := f.Repo.CreateFriendship(ctx, fr); err != nil {
		return err
	}
	if from, ok := f.Push.user(ctx, fr.RequesterID); ok && f.news(ctx, fr.CreatedAt, fr.RequesterID, fr.AddresseeID) {
		f.Push.FriendRequest(ctx, from, fr.AddresseeID)
	}
	return nil
}

func (f Friendships) AcceptFriendship(ctx context.Context, requesterID, addresseeID string, at time.Time) error {
	if err := f.Repo.AcceptFriendship(ctx, requesterID, addresseeID, at); err != nil {
		return err
	}
	if from, ok := f.Push.user(ctx, addresseeID); ok && f.news(ctx, at, requesterID, addresseeID) {
		f.Push.FriendAccepted(ctx, from, requesterID)
	}
	return nil
}

// Interactions pushes kudos and comments to the workout's owner once stored.
type Interactions struct {
	social.InteractionRepo
	Push     *Service
	Workouts domain.WorkoutRepository
}

func (in Interactions) AddKudos(ctx context.Context, workoutID, userID string, at time.Time) error {
	if err := in.InteractionRepo.AddKudos(ctx, workoutID, userID, at); err != nil {
		return err
	}
	if from, w, ok := in.about(ctx, userID, workoutID); ok {
		in.Push.Kudos(ctx, from, w)
	}
	return nil
}

func (in Interactions) CreateComment(ctx context.Context, c social.Comment) (social.Comment, error) {
	c, err := in.InteractionRepo.CreateComment(ctx, c)
	if err != nil {
		return c, err
	}
	if from, w, ok := in.about(ctx, c.Author.ID, c.ItemID); ok {
		in.Push.Comment(ctx, from, w, c.Body)
	}
	return c, nil
}

// about is who did it and to which workout; false when there's nothing to push.
func (in Interactions) about(ctx context.Context, userID, workoutID string) (domain.User, domain.Workout, bool) {
	from, ok := in.Push.user(ctx, userID)
	if !ok {
		return domain.User{}, domain.Workout{}, false
	}
	w, err := in.Workouts.FindWorkout(ctx, workoutID)
	return from, w, err == nil
}

// user is the account a push comes from; false with no Service, or none.
func (s *Service) user(ctx context.Context, id string) (domain.User, bool) {
	if s == nil {
		return domain.User{}, false
	}
	u, err := s.users.GetUser(ctx, id)
	return u, err == nil
}
