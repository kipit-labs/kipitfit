package domain

import "context"

// Kipitid is kipitid when kipitfit is connected to it: it owns people's name, language, unit and visibility, and
// their friendships, which reach kipitfit's copy by its sync. Nil when kipitfit keeps its own.
type Kipitid interface {
	// Linked pushes the friendships of userID, an account made here just linked to kipitid, to kipitid. The link
	// fails when it does. Either way the next sync takes kipitid's snapshot: the link replaced the person the sync
	// had made, or it's undone.
	Linked(ctx context.Context, userID string) error
}

// ErrKipitid is kipitid not taking a change: down, or refusing it.
var ErrKipitid = Coded(ErrUnavailable, "kipitid_failed", "kipitid didn't take the change: try again")
