package auth

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

// join is a member who came in through an admin's invite.
func join(t *testing.T, c *Service, admin domain.User, email, name string) domain.User {
	t.Helper()
	ctx := context.Background()
	inv, err := c.CreateInvite(ctx, admin, email)
	if err != nil {
		t.Fatal(err)
	}
	_, token, _ := strings.Cut(inv.Link, "token=")
	u, _, err := c.AcceptInvite(ctx, token, name, pw)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// Admins see every member and can make one admin; members can do neither.
func TestMembers(t *testing.T) {
	ctx := context.Background()
	c, _ := newService(t)
	admin := newAdmin(t, c)
	bo := join(t, c, admin, "bo@b.c", "Bo")

	ms, err := c.Members(ctx, admin)
	if err != nil || len(ms) != 2 || ms[0].Name != "Admin" || !ms[0].IsAdmin || ms[1].Email != "bo@b.c" || ms[1].IsAdmin {
		t.Fatalf("members = %+v, %v", ms, err)
	}
	if _, err := c.Members(ctx, bo); !errors.Is(err, ErrNotAdmin) {
		t.Errorf("Bo lists members: %v", err)
	}
	if err := c.MakeAdmin(ctx, bo, bo.ID); !errors.Is(err, ErrNotAdmin) {
		t.Errorf("Bo makes himself admin: %v", err)
	}
	if err := c.MakeAdmin(ctx, admin, "nope"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("unknown member: %v", err)
	}
	if err := c.MakeAdmin(ctx, admin, bo.ID); err != nil {
		t.Fatal(err)
	}
	if ms, _ := c.Members(ctx, admin); !ms[1].IsAdmin {
		t.Error("Bo isn't admin")
	}
}
