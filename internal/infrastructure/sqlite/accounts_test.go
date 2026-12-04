package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/kipit-labs/kipitid/accounts/accountstest"
	"github.com/kipit-labs/kipitid/client"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

func fixture(t *testing.T) accountstest.Fixture[domain.User] {
	return accountstest.Fixture[domain.User]{Repo: newStore(t), Account: func(u *domain.User) *accounts.Account { return &u.Account },
		Issuer: idp}
}

// The store passes the accounts module's contract, as every app's store does.
func TestAccountsContract(t *testing.T) {
	accountstest.Run(t, fixture)
}

// kipitid is the storage half of the app's accounts.Kipitid: what the store keeps of kipitid's world.
type kipitid struct{ *Store }

func (kipitid) Linked(context.Context, string) error { return nil }

func (kipitid) Synced(u domain.User) (*time.Time, bool) { return u.SessionsRevokedAt, u.KipitidBanned }

// The store's people of kipitid pass the module's contract for an app whose home provider is kipitid.
func TestAccountsKipitidContract(t *testing.T) {
	accountstest.RunKipitid(t, func(t *testing.T) accountstest.KipitidFixture[domain.User] {
		fx := fixture(t)
		s := fx.Repo.(*Store)
		return accountstest.KipitidFixture[domain.User]{Fixture: fx, Kipitid: kipitid{s},
			Sync: func(t *testing.T, subject, name string) domain.User {
				t.Helper()
				if err := s.People(idp).UpsertUser(context.Background(), client.User{Subject: subject, Name: name}); err != nil {
					t.Fatal(err)
				}
				u, err := bySubject(s, subject)
				if err != nil {
					t.Fatal(err)
				}
				return u
			}}
	})
}
