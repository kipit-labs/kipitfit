package sqlite

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/social"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

// accountstest.RunKipitid is the contract of Leave, Left and Rejoin (cmd/kipitfit); these are kipitfit's own.

// Once the app left kipitid, no write of its sync gets in, friendships included, while the app's own friends work on.
func TestSyncAfterLeaving(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	p := s.People(idp)
	ana, bo := linked(t, s, "ana@b.c", "Ana", "sub-ana"), linked(t, s, "bo@b.c", "Bo", "sub-bo")
	if err := p.UpsertUser(ctx, client.User{Subject: "sub-bo", Name: "Bo", Picture: "v1"}); err != nil {
		t.Fatal(err)
	}
	if u, _ := s.GetUser(ctx, bo.ID); u.Picture != "v1" || u.AvatarID != "sub-bo" {
		t.Fatalf("bo's picture = %q, avatar id = %q", u.Picture, u.AvatarID)
	}
	asked := social.Friendship{RequesterID: ana.ID, AddresseeID: bo.ID, CreatedAt: now()}
	if err := (SyncedFriendships{s}).CreateFriendship(ctx, asked); err != nil {
		t.Fatal(err)
	}
	if err := s.Leave(ctx, idp, ana.ID); err != nil {
		t.Fatal(err)
	}
	for what, err := range map[string]error{
		"UpsertUser":       p.UpsertUser(ctx, client.User{Subject: "sub-cy", Name: "Cy"}),
		"DeleteUser":       p.DeleteUser(ctx, "sub-bo"),
		"RevokeSessions":   p.RevokeSessions(ctx, "sub-bo", "", time.Now()),
		"SetCursor":        p.SetCursor(ctx, client.Cursor{Epoch: "e", Seq: 1}),
		"CreateFriendship": SyncedFriendships{s}.CreateFriendship(ctx, asked),
		"AcceptFriendship": SyncedFriendships{s}.AcceptFriendship(ctx, ana.ID, bo.ID, time.Now()),
		"DeleteFriendship": SyncedFriendships{s}.DeleteFriendship(ctx, ana.ID, bo.ID),
		"CreateBlock":      SyncedFriendships{s}.CreateBlock(ctx, social.Block{BlockerID: ana.ID, BlockedID: bo.ID, CreatedAt: now()}),
		"DeleteBlock":      SyncedFriendships{s}.DeleteBlock(ctx, ana.ID, bo.ID),
	} {
		if !errors.Is(err, accounts.ErrLeftKipitid) {
			t.Errorf("%s = %v", what, err)
		}
	}
	if err := s.AcceptFriendship(ctx, ana.ID, bo.ID, time.Now()); err != nil {
		t.Errorf("bo accepts ana here: %v", err)
	}
	if u, err := s.GetUser(ctx, bo.ID); err != nil || u.Picture != "" || u.AvatarID != "" {
		t.Errorf("bo's picture and avatar id, kipitid's: %q, %q, %v", u.Picture, u.AvatarID, err)
	}
}

// Back at kipitid, an account with a password of its own keeps who it was there until it links again: that signs no
// one in, and isn't kipitid's. Deleting the account deletes it, where a linked one leaves kipitid's person.
func TestKeptIdentityIsNoLink(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	boss := linked(t, s, "boss@b.c", "Boss", "sub-boss")
	bo := linked(t, s, "bo@b.c", "Bo", "sub-bo")
	for _, err := range []error{s.Leave(ctx, idp, boss.ID), s.UpdatePassword(ctx, bo.ID, "h"), s.Rejoin(ctx, idp),
		s.CreateFriendship(ctx, social.Friendship{RequesterID: boss.ID, AddresseeID: bo.ID, CreatedAt: now()})} {
		if err != nil {
			t.Fatal(err)
		}
	}
	// Bo links another provider and loses the password: the kept identity is no other way in.
	other, err := s.LinkIdentity(ctx, accounts.ExternalIdentity{UserID: bo.ID, Issuer: "https://other.example", Subject: "bo"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.UpdatePassword(ctx, bo.ID, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UnlinkIdentity(ctx, bo.ID, other.ID); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("unlinking the last way in: %v", err)
	}
	if err := s.UpdatePassword(ctx, bo.ID, "h"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.UnlinkIdentity(ctx, bo.ID, other.ID); err != nil {
		t.Fatal(err)
	}

	owner := account(t, s, "owner@b.c", "Owner")
	if err := s.SetGroup(ctx, owner.ID, accounts.GroupAdmin, true); err != nil {
		t.Fatal(err)
	}
	if err := s.LeaveUser(ctx, boss.ID); err != nil { // linked: kipitid's person stays
		t.Fatal(err)
	}
	if u, err := s.GetUser(ctx, boss.ID); err != nil || u.Email != "" {
		t.Errorf("boss = %+v, %v", u, err)
	}
	if _, err := s.GetFriendship(ctx, boss.ID, bo.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("a friendship kipitid doesn't know, kept: %v", err)
	}
	if err := s.LeaveUser(ctx, bo.ID); err != nil { // not linked: deleted
		t.Fatal(err)
	}
	if _, err := s.GetUser(ctx, bo.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("bo after deleting his account: %v", err)
	}
}
