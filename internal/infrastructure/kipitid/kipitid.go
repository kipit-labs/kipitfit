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

func (k Kipitid) UpdateProfile(ctx context.Context, userID string, p domain.ProfileChange) error {
	req := client.ProfileRequest{Name: p.Name, Language: p.Language, Visibility: p.Visibility}
	if p.Unit != nil {
		unit := string(*p.Unit)
		req.Unit = &unit
	}
	_, err := k.Puller.UpdateProfile(ctx, userID, req)
	return err
}

// Linked pushes the account's friendships to kipitid. The store's link already moved those of the person the sync
// had made onto the account.
func (k Kipitid) Linked(ctx context.Context, userID string) error {
	_, err := k.Puller.Linked(ctx, userID)
	return err
}
