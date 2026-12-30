package sqlite

import (
	"context"
	"testing"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/social"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

// Linking moves the person's blocks too, both ways round, and a block of either wins over the other's friendship; the
// request someone blocked sent stays, for them alone to see.
func TestHandOverMovesBlocks(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	p := s.People(idp)
	id := map[string]string{}
	for _, sub := range []string{"sub-ana", "sub-bo", "sub-cy", "sub-di", "sub-ed"} {
		_ = p.UpsertUser(ctx, client.User{Subject: sub, Name: sub, Picture: "v1"})
		id[sub], _ = p.UserID(ctx, sub)
	}
	person, bo, cy, di, ed := id["sub-ana"], id["sub-bo"], id["sub-cy"], id["sub-di"], id["sub-ed"]
	ana, _ := s.CreateUser(ctx, domain.User{Account: accounts.Account{Email: "ana@b.c", PasswordHash: "h"}})
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	block := func(by, of string) {
		t.Helper()
		must(s.CreateBlock(ctx, social.Block{BlockerID: by, BlockedID: of, CreatedAt: now()}))
	}
	befriend := func(from, to string, accepted bool) {
		t.Helper()
		must(s.CreateFriendship(ctx, social.Friendship{RequesterID: from, AddresseeID: to, CreatedAt: now()}))
		if accepted {
			must(s.AcceptFriendship(ctx, from, to, now()))
		}
	}
	block(person, bo) // at kipitid, friends here
	befriend(ana.ID, bo, true)
	block(cy, person) // cy blocked her at kipitid, she asked cy here: only she sees it
	befriend(ana.ID, cy, false)
	block(ana.ID, di) // here, friends at kipitid
	befriend(di, person, true)
	block(ed, person)
	block(ana.ID, ed) // both ways
	handOver(t, s, ana.ID, "sub-ana")
	for other, want := range map[string][2]bool{bo: {true, false}, cy: {false, true}, di: {true, false}, ed: {true, true}} {
		if ab, ba, err := s.BlocksBetween(ctx, ana.ID, other); err != nil || ab != want[0] || ba != want[1] {
			t.Errorf("blocks with %s = %v, %v, %v; want %v", other, ab, ba, err, want)
		}
	}
	cs, err := s.ListConnections(ctx, ana.ID)
	if err != nil || len(cs) != 1 || cs[0].Person.ID != cy || cs[0].Relation != social.RelationOutgoing || cs[0].Person.Picture != "v1" || cs[0].Person.AvatarID != "sub-cy" {
		t.Errorf("ana's connections = %+v, %v; want her request to cy", cs, err)
	}
	if cs, err := s.ListConnections(ctx, cy); err != nil || len(cs) != 0 {
		t.Errorf("cy's connections = %+v, %v", cs, err)
	}
	if u, _ := s.GetUser(ctx, ana.ID); u.Picture != "v1" || u.AvatarID != "sub-ana" {
		t.Errorf("ana's picture = %q, avatar id = %q", u.Picture, u.AvatarID)
	}
}
