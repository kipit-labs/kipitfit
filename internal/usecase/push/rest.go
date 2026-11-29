package push

import (
	"context"
	"slices"
	"time"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

var ErrRestEnd = domain.Coded(domain.ErrInvalid, "rest_end_invalid", "a rest ends within the hour")

const maxRest = time.Hour

type stopper interface{ Stop() bool }

// ScheduleRest pushes "rest over" at endsAt to me's browser at endpoint: the app asks when it goes to the background
// mid-rest, where it can't ring itself. It replaces me's last one.
// shortcut: the timers live in memory, a restart loses the rests under way; keep them in the database if that matters.
func (s *Service) ScheduleRest(ctx context.Context, me domain.User, endsAt time.Time, endpoint string) error {
	wait := time.Until(endsAt)
	if wait <= 0 || wait > maxRest {
		return ErrRestEnd
	}
	subs, err := s.subs.ListPushSubscriptions(ctx, me.ID)
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(subs, func(d domain.PushSubscription) bool { return d.Endpoint == endpoint }) {
		return domain.ErrPushEndpoint
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if t := s.rests[me.ID]; t != nil {
		t.Stop()
	}
	var t stopper
	t = s.after(wait, func() {
		s.mu.Lock()
		if s.rests[me.ID] == t {
			delete(s.rests, me.ID)
		}
		s.mu.Unlock()
		s.notify(context.Background(), me.ID, domain.PushRest, endpoint, func(fr bool) domain.PushMessage {
			return domain.PushMessage{Title: pick(fr, "Rest over", "Repos terminé"), Body: pick(fr, "Next set!", "Série suivante !"), URL: "/live", Tag: "rest"}
		})
	})
	s.rests[me.ID] = t
	return nil
}

// CancelRest stops me's scheduled rest push, if any: the app is back, or the rest was skipped.
func (s *Service) CancelRest(me domain.User) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if t := s.rests[me.ID]; t != nil {
		t.Stop()
		delete(s.rests, me.ID)
	}
}
