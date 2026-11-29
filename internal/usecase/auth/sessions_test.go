package auth

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

const iPhone = "Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X)"

// A session records its browser on use, at most every few minutes; its owner lists and ends them.
func TestSessions(t *testing.T) {
	ctx := context.Background()
	c, users := newService(t)
	admin := newAdmin(t, c)
	bo := join(t, c, admin, "bo@b.c", "Bo")
	_, phone, _ := c.Login(ctx, "admin@example.com", pw)
	_, laptop, _ := c.Login(ctx, "admin@example.com", pw)
	_, bos, _ := c.Login(ctx, "bo@b.c", pw)

	if _, err := c.Authenticate(ctx, phone, iPhone); err != nil {
		t.Fatal(err)
	}
	before := users.touches
	_, _ = c.Authenticate(ctx, phone, iPhone)
	if users.touches != before {
		t.Error("a session used again right away was written again")
	}
	_, _ = c.Authenticate(ctx, laptop, "")

	list, err := c.Sessions(ctx, admin, phone)
	if err != nil || len(list) != 3 {
		t.Fatalf("sessions = %+v, %v", list, err)
	}
	var cur Session
	for _, s := range list {
		if s.Current {
			cur = s
		}
	}
	if cur.UserAgent != iPhone || cur.LastSeenAt.IsZero() || cur.ID == "" || cur.ID == phone {
		t.Errorf("current = %+v", cur)
	}

	// Bo can't end the admin's session; the admin ends one, then all but the phone.
	if _, err := c.SignOutSession(ctx, bo, cur.ID, bos); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Authenticate(ctx, phone, ""); err != nil {
		t.Errorf("Bo signed the admin out: %v", err)
	}
	if current, err := c.SignOutSession(ctx, admin, cur.ID, phone); err != nil || !current {
		t.Errorf("sign out this device: current = %v, %v", current, err)
	}
	if _, err := c.Authenticate(ctx, phone, ""); !errors.Is(err, domain.ErrUnauthorized) {
		t.Errorf("phone still signed in: %v", err)
	}
	_, phone, _ = c.Login(ctx, "admin@example.com", pw)
	if err := c.SignOutOthers(ctx, admin, phone); err != nil {
		t.Fatal(err)
	}
	if list, _ := c.Sessions(ctx, admin, phone); len(list) != 1 || !list[0].Current {
		t.Errorf("after signing out the others: %+v", list)
	}
	if _, err := c.Authenticate(ctx, bos, ""); err != nil {
		t.Errorf("Bo was signed out too: %v", err)
	}
}

// A user agent past maxUserAgent is cut: a client can't store a novel in the sessions list.
func TestSessionUserAgentCut(t *testing.T) {
	ctx := context.Background()
	c, users := newService(t)
	newAdmin(t, c)
	_, token, _ := c.Login(ctx, "admin@example.com", pw)
	_, _ = c.Authenticate(ctx, token, strings.Repeat("x", 1000))
	if s := users.sessions[hashToken(token)]; len(s.UserAgent) != maxUserAgent {
		t.Errorf("user agent kept %d bytes", len(s.UserAgent))
	}
}
