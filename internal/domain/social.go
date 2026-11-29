package domain

import "github.com/kipit-labs/kipitid/social"

// The friend, visibility, kudos and comment rules and types are the kipitid
// social module's; kipitfit keeps its coded error and what a User shows.

var ErrVisibility = Coded(ErrInvalid, "visibility_invalid", "visibility is private, friends or public")

func (u User) Person() social.Person { return social.Person{ID: u.ID, Name: u.Name} }
