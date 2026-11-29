package kipitid

import (
	"context"
	"errors"

	"github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/social"
)

// Friends is kipitid's friends service, but for a friendship kipitid can't know: one with an account made here and
// never linked, from before kipitfit knew kipitid, is the app's alone, and removing it goes to Local, the app's own.
type Friends struct {
	*client.Friends
	Local  *social.Service
	People client.People
}

func (f Friends) RemoveFriend(ctx context.Context, viewerID, otherID string) error {
	if viewerID != "" {
		for _, id := range []string{viewerID, otherID} {
			if _, err := f.People.Subject(ctx, id); errors.Is(err, social.ErrNotFound) {
				return f.Local.RemoveFriend(ctx, viewerID, otherID)
			} else if err != nil {
				return err
			}
		}
	}
	return f.Friends.RemoveFriend(ctx, viewerID, otherID)
}
