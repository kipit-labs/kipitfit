package workouts

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

var (
	ErrCommentEmpty   = domain.Coded(domain.ErrInvalid, "comment_empty", "write a comment first")
	ErrCommentTooLong = domain.Coded(domain.ErrInvalid, "comment_too_long", fmt.Sprintf("a comment is at most %d characters", domain.MaxComment))
)

func init() { ErrCommentTooLong.Params = map[string]any{"max": domain.MaxComment} }

// SetKudos gives or takes back me's kudos on a workout me may see.
func (s *Service) SetKudos(ctx context.Context, me domain.User, id string, on bool) error {
	w, _, err := s.visibleWorkout(ctx, me, id)
	if err != nil {
		return err
	}
	if on {
		if err := s.interactions.AddKudos(ctx, id, me.ID); err != nil {
			return err
		}
		s.push.Kudos(ctx, me, w)
		return nil
	}
	return s.interactions.RemoveKudos(ctx, id, me.ID)
}

// Comments returns the comments on a workout me may see, oldest first.
func (s *Service) Comments(ctx context.Context, me domain.User, id string) ([]domain.Comment, error) {
	if _, _, err := s.visibleWorkout(ctx, me, id); err != nil {
		return nil, err
	}
	return s.interactions.ListComments(ctx, id)
}

// PostComment leaves me's comment on a workout me may see.
func (s *Service) PostComment(ctx context.Context, me domain.User, id, body string) (domain.Comment, error) {
	w, _, err := s.visibleWorkout(ctx, me, id)
	if err != nil {
		return domain.Comment{}, err
	}
	body = strings.TrimSpace(body)
	if body == "" {
		return domain.Comment{}, ErrCommentEmpty
	}
	if utf8.RuneCountInString(body) > domain.MaxComment {
		return domain.Comment{}, ErrCommentTooLong
	}
	c, err := s.interactions.CreateComment(ctx, domain.Comment{WorkoutID: id, UserID: me.ID, Body: body})
	if err == nil {
		s.push.Comment(ctx, me, w, body)
	}
	return c, err
}

// DeleteComment removes a comment: its author and the workout's owner may.
func (s *Service) DeleteComment(ctx context.Context, me domain.User, id, commentID string) error {
	w, _, err := s.visibleWorkout(ctx, me, id)
	if err != nil {
		return err
	}
	c, err := s.interactions.GetComment(ctx, id, commentID)
	if err != nil {
		return err
	}
	if c.UserID != me.ID && w.UserID != me.ID {
		return domain.ErrNotFound
	}
	return s.interactions.DeleteComment(ctx, commentID)
}
