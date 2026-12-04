package domain

// ErrKipitid is kipitid not taking a change: down, or refusing it.
var ErrKipitid = Coded(ErrUnavailable, "kipitid_failed", "kipitid didn't take the change: try again")
