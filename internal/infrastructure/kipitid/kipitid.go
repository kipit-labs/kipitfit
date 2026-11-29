// Package kipitid is kipitid as kipitfit's domain.Kipitid: the client module's puller, over the store's People.
package kipitid

import (
	"context"
	"log/slog"

	"github.com/kipit-labs/kipitid/client"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

type Kipitid struct {
	Puller *client.Puller
	People client.People
	Log    *slog.Logger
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

// Linked pushes the account's friendships, then makes the next sync a snapshot: the link took the place of the
// person the sync had made, with their friendships, which the snapshot brings onto the account; or the link is
// undone, and the snapshot brings the person back. Linked, it syncs at once.
func (k Kipitid) Linked(ctx context.Context, userID string) error {
	_, err := k.Puller.Linked(ctx, userID)
	cur, cerr := k.People.Cursor(ctx)
	if cerr == nil {
		cur.Epoch = ""
		cerr = k.People.SetCursor(ctx, cur)
	}
	if cerr != nil {
		k.Log.Error("kipitid: a link needs a snapshot, which the next sync can't know", "err", cerr)
	}
	if err == nil {
		if err := k.Puller.Sync(ctx); err != nil {
			k.Log.Warn("kipitid: the snapshot after a link failed, the next sync takes it", "err", err)
		}
	}
	return err
}
