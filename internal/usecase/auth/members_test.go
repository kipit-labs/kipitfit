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

// An account goes with its password; the only admin can't leave the others without one, unless alone.
func TestDeleteMe(t *testing.T) {
	ctx := context.Background()
	c, users := newService(t)
	admin := newAdmin(t, c)
	bo := join(t, c, admin, "bo@b.c", "Bo")
	cy := join(t, c, admin, "cy@b.c", "Cy")

	if err := c.DeleteMe(ctx, bo, "", "wrong password!"); !errors.Is(err, ErrWrongPassword) {
		t.Errorf("wrong password: %v", err)
	}
	if err := c.DeleteMe(ctx, bo, "", pw); err != nil {
		t.Fatal(err)
	}
	if _, ok := users.users[bo.ID]; ok {
		t.Error("Bo is still there")
	}
	if err := c.DeleteMe(ctx, admin, "", pw); !errors.Is(err, ErrLastAdmin) {
		t.Errorf("only admin, Cy left: %v", err)
	}
	if err := c.MakeAdmin(ctx, admin, cy.ID); err != nil {
		t.Fatal(err)
	}
	if err := c.DeleteMe(ctx, admin, "", pw); err != nil {
		t.Fatalf("another admin left: %v", err)
	}
	cy, _ = users.GetUser(ctx, cy.ID)
	if err := c.DeleteMe(ctx, cy, "", pw); err != nil {
		t.Fatalf("the last account: %v", err)
	}
	if n, _ := users.CountUsers(ctx); n != 0 {
		t.Errorf("%d accounts left", n)
	}
}
