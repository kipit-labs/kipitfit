package social

import (
	"cmp"
	"context"
	"slices"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

// fakeUsers holds accounts by id.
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

// fakeFriends keeps friendships like the SQLite store: one per pair.
type fakeFriends struct {
	users fakeUsers
	pairs map[[2]string]domain.Friendship
}

func key(a, b string) [2]string {
	if a > b {
		a, b = b, a
	}
	return [2]string{a, b}
}

func (f *fakeFriends) GetFriendship(_ context.Context, a, b string) (domain.Friendship, error) {
	fr, ok := f.pairs[key(a, b)]
	if !ok {
		return domain.Friendship{}, domain.ErrNotFound
	}
	return fr, nil
}

func (f *fakeFriends) CreateFriendship(_ context.Context, fr domain.Friendship) error {
	k := key(fr.RequesterID, fr.AddresseeID)
	if _, ok := f.pairs[k]; ok {
		return domain.ErrConflict
	}
	f.pairs[k] = fr
	return nil
}

func (f *fakeFriends) AcceptFriendship(_ context.Context, requesterID, addresseeID string) error {
	k := key(requesterID, addresseeID)
	fr, ok := f.pairs[k]
	if !ok || fr.RequesterID != requesterID || fr.Accepted {
		return domain.ErrNotFound
	}
	fr.Accepted = true
	f.pairs[k] = fr
	return nil
}

func (f *fakeFriends) DeleteFriendship(_ context.Context, a, b string) error {
	k := key(a, b)
	if _, ok := f.pairs[k]; !ok {
		return domain.ErrNotFound
	}
	delete(f.pairs, k)
	return nil
}

func (f *fakeFriends) ListConnections(_ context.Context, userID string) ([]domain.Connection, error) {
	out := []domain.Connection{}
	for k, fr := range f.pairs {
		other := k[0]
		if other == userID {
			other = k[1]
		} else if k[1] != userID {
			continue
		}
		out = append(out, domain.Connection{User: f.users.byID[other].Person(), Relation: fr.RelationFor(userID), Since: fr.CreatedAt})
	}
	slices.SortFunc(out, func(a, b domain.Connection) int { return cmp.Compare(a.User.Name, b.User.Name) })
	return out, nil
}
