package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/accounts"

	"github.com/kipit-labs/kipitid/client"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

// Signing out of one kipitid session ends the sessions signed in from it, and those that recorded none (from before
// kipitid said, or a password's); the user's sessions from their other kipitid sessions, and after it, stay. It isn't
// a sign-out everywhere: the sign-ins kipitid makes from the other sessions still start one.
func TestPeopleRevokeOneKipitidSession(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	p := s.People(idp)
	ana := linked(t, s, "ana@b.c", "Ana", "sub-ana")
	bo := linked(t, s, "bo@b.c", "Bo", "sub-bo")
	for hash, sess := range map[string]accounts.Session{
		"phone": {UserID: ana.ID, SID: "sid-phone"}, "laptop": {UserID: ana.ID, SID: "sid-laptop"}, "older": {UserID: ana.ID},
		"bo": {UserID: bo.ID, SID: "sid-phone"},
	} {
		session(t, s, hash, sess.UserID, sess.SID, time.Now())
	}
	if got, err := s.GetSession(ctx, "phone"); err != nil || got.SID != "sid-phone" {
		t.Fatalf("phone = %+v, %v", got, err)
	}
	at := time.Now().Add(time.Minute)
	if err := p.RevokeSessions(ctx, "sub-ana", "sid-phone", at); err != nil {
		t.Fatal(err)
	}
	for hash, kept := range map[string]bool{"phone": false, "older": false, "laptop": true, "bo": true} {
		if _, err := s.GetSession(ctx, hash); (err == nil) != kept {
			t.Errorf("%s: %v, want kept %v", hash, err, kept)
		}
	}
	if got, _ := s.GetUser(ctx, ana.ID); got.SessionsRevokedAt != nil {
		t.Errorf("one session's sign-out recorded as everywhere: %v", got.SessionsRevokedAt)
	}
	// Signed in from the phone again since: a sign-out of it from before ends nothing new.
	session(t, s, "phone-2", ana.ID, "sid-phone", time.Now())
	if err := p.RevokeSessions(ctx, "sub-ana", "sid-phone", time.Now().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetSession(ctx, "phone-2"); err != nil {
		t.Errorf("signed in since: %v", err)
	}
}

// A sign-in kipitid made before a sign-out but held until after it (waiting to link, say, or a callback late) starts a
// session dated by kipitid's auth time, on kipitid's clock like the sign-out: the sign-out ends it.
func TestPeopleRevokeHeldSignIn(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	p := s.People(idp)
	ana := linked(t, s, "ana@b.c", "Ana", "sub-ana")
	signOut := time.Now().Add(-time.Minute)
	for _, sid := range []string{"sid-phone", ""} {
		for hash, authAt := range map[string]time.Time{"held": signOut.Add(-time.Hour), "since": time.Now()} {
			session(t, s, hash, ana.ID, "sid-phone", authAt)
		}
		if err := p.RevokeSessions(ctx, "sub-ana", sid, signOut); err != nil {
			t.Fatal(err)
		}
		if _, err := s.GetSession(ctx, "held"); !domain.IsKind(err, domain.ErrNotFound) {
			t.Errorf("sid %q, held past the sign-out: %v", sid, err)
		}
		if _, err := s.GetSession(ctx, "since"); err != nil {
			t.Errorf("sid %q, signed in since: %v", sid, err)
		}
		_ = s.DeleteSession(ctx, "since")
	}
}

// kipitid's bans and sign-outs everywhere stay on the user, for the sign-ins kipitid made before them: the last
// sign-out wins, and a link takes the person's. A user's SessionsRevokedAt is any sign-out, of one kipitid session
// too: only RevokeSessions keeps one, which knows which it was.
func TestPeopleKeepsSignOuts(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	p := s.People(idp)
	at := time.Date(2026, 11, 20, 18, 0, 0, 0, time.UTC)
	ana := linked(t, s, "ana@b.c", "Ana", "sub-ana")
	if err := p.RevokeSessions(ctx, "sub-ana", "", at); err != nil {
		t.Fatal(err)
	}
	if err := p.RevokeSessions(ctx, "sub-ana", "", at.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.GetUser(ctx, ana.ID); !revokedAt(got).Equal(at) || got.KipitidBanned {
		t.Errorf("ana = %+v", got)
	}
	earlier := at.Add(-time.Minute)
	if err := p.UpsertUser(ctx, client.User{Subject: "sub-ana", Name: "Ana", Banned: true, SessionsRevokedAt: &earlier}); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.GetUser(ctx, ana.ID); !revokedAt(got).Equal(at) || !got.KipitidBanned {
		t.Errorf("ana banned = %+v", got)
	}
	later := at.Add(time.Hour)
	if err := p.UpsertUser(ctx, client.User{Subject: "sub-ana", Name: "Ana", SessionsRevokedAt: &later}); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.GetUser(ctx, ana.ID); got.KipitidBanned || !revokedAt(got).Equal(at) {
		t.Errorf("ana unbanned = %+v", got)
	}

	if err := p.UpsertUser(ctx, client.User{Subject: "sub-bo", Name: "Bo", Banned: true}); err != nil {
		t.Fatal(err)
	}
	if err := p.RevokeSessions(ctx, "sub-bo", "", later); err != nil {
		t.Fatal(err)
	}
	bo, _ := s.CreateUser(ctx, domain.User{Account: accounts.Account{Email: "bo@b.c", PasswordHash: "h"}})
	handOver(t, s, bo.ID, "sub-bo")
	if got, _ := s.GetUser(ctx, bo.ID); !got.KipitidBanned || !revokedAt(got).Equal(later) {
		t.Errorf("bo linked = %+v", got)
	}
}

// revokedAt is kipitid's last sign-out everywhere the sync wrote on u, zero for none.
func revokedAt(u domain.User) time.Time {
	if u.SessionsRevokedAt == nil {
		return time.Time{}
	}
	return *u.SessionsRevokedAt
}
