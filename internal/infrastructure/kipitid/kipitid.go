// Package kipitid is kipitid as kipitfit's domain.Kipitid, over the client module's puller.
package kipitid

import (
	"context"

	"github.com/kipit-labs/kipitid/client"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

type Kipitid struct {
	Puller *client.Puller
}

var _ domain.Kipitid = Kipitid{}

// Linked pushes the account's friendships to kipitid, then pulls: the client pulls only when the push merged
// something, and kipitid's profile must reach the account while its link is still owed. The store's link already
// moved the friendships of the person the sync had made onto the account.
func (k Kipitid) Linked(ctx context.Context, userID string) error {
	if _, err := k.Puller.Linked(ctx, userID); err != nil {
		return err
	}
	return k.Puller.Sync(ctx)
}
