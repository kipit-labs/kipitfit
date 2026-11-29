package push

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

// What each notification says, in English or French: the recipient's language, not the sender's.

const maxBody = 200

func excerpt(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) <= maxBody {
		return s
	}
	return string([]rune(s)[:maxBody-1]) + "…"
}

func pick(fr bool, en, frText string) string {
	if fr {
		return frText
	}
	return en
}

// Kudos tells a workout's owner someone gave it kudos.
func (s *Service) Kudos(ctx context.Context, from domain.User, w domain.Workout) {
	if from.ID == w.UserID {
		return
	}
	s.notify(ctx, w.UserID, domain.PushKudos, "", func(fr bool) domain.PushMessage {
		return domain.PushMessage{Title: pick(fr, from.Name+" gave you kudos", from.Name+" vous félicite"), Body: w.Title,
			URL: "/workouts/" + w.ID, Tag: "kudos-" + w.ID}
	})
}

// Comment tells a workout's owner someone commented on it.
func (s *Service) Comment(ctx context.Context, from domain.User, w domain.Workout, body string) {
	if from.ID == w.UserID {
		return
	}
	s.notify(ctx, w.UserID, domain.PushComment, "", func(fr bool) domain.PushMessage {
		return domain.PushMessage{Title: pick(fr, from.Name+" commented on "+w.Title, from.Name+" a commenté "+w.Title), Body: excerpt(body),
			URL: "/workouts/" + w.ID, Tag: "comment-" + w.ID}
	})
}

// FriendRequest tells to that from asked to be friends.
func (s *Service) FriendRequest(ctx context.Context, from domain.User, to string) {
	s.notify(ctx, to, domain.PushFriend, "", func(fr bool) domain.PushMessage {
		return domain.PushMessage{Title: pick(fr, from.Name+" wants to be friends", from.Name+" vous demande en ami"),
			URL: "/users/" + from.ID, Tag: "friend-" + from.ID}
	})
}

// FriendAccepted tells to that from accepted their request.
func (s *Service) FriendAccepted(ctx context.Context, from domain.User, to string) {
	s.notify(ctx, to, domain.PushFriend, "", func(fr bool) domain.PushMessage {
		return domain.PushMessage{Title: pick(fr, from.Name+" accepted your friend request", from.Name+" a accepté votre demande"),
			URL: "/users/" + from.ID, Tag: "friend-" + from.ID}
	})
}
