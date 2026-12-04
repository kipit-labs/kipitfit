package push

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"slices"

	"github.com/kipit-labs/kipitid/accounts"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

type fakeSubs struct{ list []domain.PushSubscription }

func (f *fakeSubs) ListPushSubscriptions(_ context.Context, userID string) ([]domain.PushSubscription, error) {
	var out []domain.PushSubscription
	for _, s := range f.list {
		if s.UserID == userID {
			out = append(out, s)
		}
	}
	return out, nil
}

func (f *fakeSubs) SavePushSubscription(_ context.Context, s domain.PushSubscription) (domain.PushSubscription, error) {
	f.list = slices.DeleteFunc(f.list, func(o domain.PushSubscription) bool { return o.Endpoint == s.Endpoint })
	f.list = append(f.list, s)
	return s, nil
}

func (f *fakeSubs) DeletePushSubscription(_ context.Context, userID, endpoint string) error {
	f.list = slices.DeleteFunc(f.list, func(o domain.PushSubscription) bool { return o.UserID == userID && o.Endpoint == endpoint })
	return nil
}

func (f *fakeSubs) DeletePushEndpoint(_ context.Context, endpoint string) error {
	f.list = slices.DeleteFunc(f.list, func(o domain.PushSubscription) bool { return o.Endpoint == endpoint })
	return nil
}

type fakeSettings map[string]string

func (f fakeSettings) Setting(_ context.Context, k string) (string, error) { return f[k], nil }
func (f fakeSettings) SetSetting(_ context.Context, k, v string) error     { f[k] = v; return nil }

type fakeUsers struct {
	domain.UserRepository // only GetUser is used
	byID                  map[string]domain.User
}

func (f fakeUsers) GetUser(_ context.Context, id string) (domain.User, error) {
	u, ok := f.byID[id]
	if !ok {
		return domain.User{}, domain.ErrNotFound
	}
	return u, nil
}

type sent struct {
	endpoint string
	m        domain.PushMessage
}

// fakeSender records what it sends; gone endpoints answer ErrPushGone, broken ones another error.
type fakeSender struct {
	sent         []sent
	gone, broken map[string]bool
	keys         int
}

func (f *fakeSender) NewVAPID() (domain.VAPID, error) {
	f.keys++
	return domain.VAPID{PublicKey: "pub", PrivateKey: "priv"}, nil
}

func (f *fakeSender) Send(_ context.Context, v domain.VAPID, subject string, s domain.PushSubscription, m domain.PushMessage) error {
	if v.PrivateKey != "priv" || subject != "https://fit.example" {
		return errors.New("wrong keys or subject")
	}
	if f.gone[s.Endpoint] {
		return domain.ErrPushGone
	}
	if f.broken[s.Endpoint] {
		return errors.New("push service down")
	}
	f.sent = append(f.sent, sent{s.Endpoint, m})
	return nil
}

type env struct {
	*Service
	subs     *fakeSubs
	sender   *fakeSender
	settings fakeSettings
	ana, bo  domain.User
}

func newEnv() env {
	ana := domain.User{Account: accounts.Account{ID: "ana", Name: "Ana", Language: "en"}}
	bo := domain.User{Account: accounts.Account{ID: "bo", Name: "Bo", Language: "fr"}}
	subs := &fakeSubs{}
	sender := &fakeSender{gone: map[string]bool{}, broken: map[string]bool{}}
	settings := fakeSettings{}
	s := NewService(subs, settings, fakeUsers{byID: map[string]domain.User{ana.ID: ana, bo.ID: bo}}, sender, "https://fit.example",
		slog.New(slog.NewTextHandler(io.Discard, nil)))
	s.run = func(f func()) { f() }
	return env{Service: s, subs: subs, sender: sender, settings: settings, ana: ana, bo: bo}
}

// A browser's keys, as valid as they need to be here.
const testKey, testAuth = "BHfIbkedHn47s1CV319c69Z74GWJ-uuIGSAxJVysVVsf2hv4TlAxw9YDqGaPmOHyOgf7GFxR0ZuagoyIKJgAmL0", "AAECAwQFBgcICQoLDA0ODw"
