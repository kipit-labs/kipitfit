// Package push sends users Web Push notifications on the browsers they turned them on in: kudos and comments on
// their workouts, friend requests, and the end of a rest.
package push

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

// vapidSetting holds the VAPID key pair, made on first use.
const vapidSetting = "webpush"

const (
	maxDeviceName = 100
	sendTimeout   = 30 * time.Second
)

// Service sends pushes. A nil *Service sends nothing, for use cases built without it.
type Service struct {
	subs     domain.PushRepository
	settings domain.SettingRepository
	users    domain.UserRepository
	sender   domain.PushSender
	subject  string // who push services may contact: the app's address
	log      *slog.Logger
	// run sends in the background, so a kudos doesn't wait for Apple; unit tests run it in line.
	run   func(func())
	sends sync.WaitGroup

	// after starts a timer: time.AfterFunc, a fake clock in tests.
	after func(time.Duration, func()) stopper

	mu    sync.Mutex
	vapid *domain.VAPID
	rests map[string]stopper // by user
}

func NewService(subs domain.PushRepository, settings domain.SettingRepository, users domain.UserRepository,
	sender domain.PushSender, appURL string, log *slog.Logger,
) *Service {
	s := &Service{subs: subs, settings: settings, users: users, sender: sender, subject: appURL, log: log}
	s.run = s.sends.Go
	s.after = func(d time.Duration, f func()) stopper { return time.AfterFunc(d, f) }
	s.rests = map[string]stopper{}
	return s
}

// Wait returns once the pushes under way are sent, so shutting down doesn't drop them.
func (s *Service) Wait() { s.sends.Wait() }

func (s *Service) keys(ctx context.Context) (domain.VAPID, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.vapid != nil {
		return *s.vapid, nil
	}
	var v domain.VAPID
	raw, err := s.settings.Setting(ctx, vapidSetting)
	if err != nil {
		return v, err
	}
	if raw == "" || json.Unmarshal([]byte(raw), &v) != nil || v.PrivateKey == "" {
		if v, err = s.sender.NewVAPID(); err != nil {
			return v, err
		}
		b, _ := json.Marshal(v)
		if err := s.settings.SetSetting(ctx, vapidSetting, string(b)); err != nil {
			return v, err
		}
	}
	s.vapid = &v
	return v, nil
}

// Devices is the key browsers subscribe with, and me's browsers that get pushes.
type Devices struct {
	PublicKey string                    `json:"publicKey"`
	Devices   []domain.PushSubscription `json:"devices"`
}

func (s *Service) Devices(ctx context.Context, me domain.User) (Devices, error) {
	v, err := s.keys(ctx)
	if err != nil {
		return Devices{}, err
	}
	ds, err := s.subs.ListPushSubscriptions(ctx, me.ID)
	if ds == nil {
		ds = []domain.PushSubscription{}
	}
	return Devices{PublicKey: v.PublicKey, Devices: ds}, err
}

// Subscription is the browser's PushSubscription.toJSON(), and a name to tell devices apart.
type Subscription struct {
	Name     string `json:"name"`
	Endpoint string `json:"endpoint"`
	// ExpirationTime comes with the rest; push services give none in practice, and a gone one is dropped anyway.
	ExpirationTime *int64 `json:"expirationTime"`
	Keys           struct {
		P256dh string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
}

func (s *Service) Subscribe(ctx context.Context, me domain.User, in Subscription) error {
	if !domain.ValidPushEndpoint(in.Endpoint) || !domain.ValidPushKeys(in.Keys.P256dh, in.Keys.Auth) {
		return domain.ErrPushEndpoint
	}
	name := strings.TrimSpace(in.Name)
	if utf8.RuneCountInString(name) > maxDeviceName {
		name = string([]rune(name)[:maxDeviceName])
	}
	_, err := s.subs.SavePushSubscription(ctx, domain.PushSubscription{UserID: me.ID, Name: name, Endpoint: in.Endpoint, P256dh: in.Keys.P256dh, Auth: in.Keys.Auth})
	return err
}

func (s *Service) Unsubscribe(ctx context.Context, me domain.User, endpoint string) error {
	return s.subs.DeletePushSubscription(ctx, me.ID, endpoint)
}

// notify sends what message makes, in the recipient's language, to every browser of theirs (only that one, when
// set), unless they turned kind off. It returns at once; failures are logged, gone browsers forgotten.
func (s *Service) notify(ctx context.Context, to string, kind domain.PushKind, only string, message func(fr bool) domain.PushMessage) {
	if s == nil {
		return
	}
	ctx = context.WithoutCancel(ctx) // the request that caused it is over before the push goes
	s.run(func() {
		ctx, cancel := context.WithTimeout(ctx, sendTimeout)
		defer cancel()
		u, err := s.users.GetUser(ctx, to)
		if err != nil || u.Muted(kind) {
			return
		}
		subs, err := s.subs.ListPushSubscriptions(ctx, to)
		if err != nil || len(subs) == 0 {
			return
		}
		v, err := s.keys(ctx)
		if err != nil {
			s.log.Error("push keys", "err", err)
			return
		}
		m := message(u.Language == "fr")
		for _, sub := range subs {
			if only != "" && sub.Endpoint != only {
				continue
			}
			err := s.sender.Send(ctx, v, s.subject, sub, m)
			switch {
			case errors.Is(err, domain.ErrPushGone):
				_ = s.subs.DeletePushEndpoint(ctx, sub.Endpoint)
			case err != nil:
				s.log.Warn("push", "kind", kind, "device", sub.Name, "err", err)
			}
		}
	})
}
