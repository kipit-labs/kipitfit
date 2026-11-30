package sqlite

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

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
	ana, _ := s.CreateUser(ctx, domain.User{Email: "ana@b.c", Issuer: idp, Subject: "sub-ana"})
	bo, _ := s.CreateUser(ctx, domain.User{Email: "bo@b.c", Issuer: idp, Subject: "sub-bo"})
	for hash, sess := range map[string]domain.Session{
		"phone": {UserID: ana.ID, SID: "sid-phone"}, "laptop": {UserID: ana.ID, SID: "sid-laptop"}, "older": {UserID: ana.ID},
		"bo": {UserID: bo.ID, SID: "sid-phone"},
	} {
		sess.TokenHash, sess.ExpiresAt = hash, time.Now().Add(time.Hour)
		if err := s.CreateSession(ctx, sess); err != nil {
			t.Fatal(err)
		}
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
	if got, _ := s.GetUser(ctx, ana.ID); !got.SessionsRevokedAt.IsZero() {
		t.Errorf("one session's sign-out recorded as everywhere: %v", got.SessionsRevokedAt)
	}
	// Signed in from the phone again since: a sign-out of it from before ends nothing new.
	_ = s.CreateSession(ctx, domain.Session{TokenHash: "phone-2", UserID: ana.ID, SID: "sid-phone", ExpiresAt: time.Now().Add(time.Hour)})
	if err := p.RevokeSessions(ctx, "sub-ana", "sid-phone", time.Now().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetSession(ctx, "phone-2"); err != nil {
		t.Errorf("signed in since: %v", err)
	}
}

// A sign-in kipitid made before a sign-out but held until after it (waiting to link, say, or a callback late) starts a
// session kipitfit dates after it: the sign-out ends it by kipitid's auth time, on kipitid's clock like the sign-out.
func TestPeopleRevokeHeldSignIn(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	p := s.People(idp)
	ana, _ := s.CreateUser(ctx, domain.User{Email: "ana@b.c", Issuer: idp, Subject: "sub-ana"})
	signOut := time.Now().Add(-time.Minute)
	for _, sid := range []string{"sid-phone", ""} {
		for hash, authAt := range map[string]time.Time{"held": signOut.Add(-time.Hour), "since": time.Now()} {
			err := s.CreateSession(ctx, domain.Session{TokenHash: hash, UserID: ana.ID, SID: "sid-phone", AuthAt: authAt,
				IDToken: "eyJ", ExpiresAt: time.Now().Add(time.Hour)})
			if err != nil {
				t.Fatal(err)
			}
		}
		if err := p.RevokeSessions(ctx, "sub-ana", sid, signOut); err != nil {
			t.Fatal(err)
		}
		if _, err := s.GetSession(ctx, "held"); !errors.Is(err, domain.ErrNotFound) {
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
	ana, _ := s.CreateUser(ctx, domain.User{Email: "ana@b.c", Issuer: idp, Subject: "sub-ana"})
	if err := p.RevokeSessions(ctx, "sub-ana", "", at); err != nil {
		t.Fatal(err)
	}
	if err := p.RevokeSessions(ctx, "sub-ana", "", at.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.GetUser(ctx, ana.ID); !got.SessionsRevokedAt.Equal(at) || got.Banned {
		t.Errorf("ana = %+v", got)
	}
	earlier := at.Add(-time.Minute)
	if err := p.UpsertUser(ctx, client.User{Subject: "sub-ana", Name: "Ana", Banned: true, SessionsRevokedAt: &earlier}); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.GetUser(ctx, ana.ID); !got.SessionsRevokedAt.Equal(at) || !got.Banned {
		t.Errorf("ana banned = %+v", got)
	}
	later := at.Add(time.Hour)
	if err := p.UpsertUser(ctx, client.User{Subject: "sub-ana", Name: "Ana", SessionsRevokedAt: &later}); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.GetUser(ctx, ana.ID); got.Banned || !got.SessionsRevokedAt.Equal(at) {
		t.Errorf("ana unbanned = %+v", got)
	}

	if err := p.UpsertUser(ctx, client.User{Subject: "sub-bo", Name: "Bo", Banned: true}); err != nil {
		t.Fatal(err)
	}
	if err := p.RevokeSessions(ctx, "sub-bo", "", later); err != nil {
		t.Fatal(err)
	}
	bo, _ := s.CreateUser(ctx, domain.User{Email: "bo@b.c", PasswordHash: "h"})
	if err := s.LinkSubject(ctx, bo.ID, idp, "sub-bo", true); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.GetUser(ctx, bo.ID); !got.Banned || !got.SessionsRevokedAt.Equal(later) {
		t.Errorf("bo linked = %+v", got)
	}
}

// The sessions from before kipitfit kept kipitid's sid hold, and any sign-out of the user at kipitid ends them.
func TestMigrateSessionSID(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "k.db")
	db := openBefore(t, path, "00021")
	for _, q := range []string{
		"INSERT INTO users (id, email, password_hash, created_at, issuer, subject) VALUES ('a', 'a@b.c', '', '2026-11-01', '" + idp + "', 'sub-a')",
		"INSERT INTO sessions (token_hash, user_id, created_at, expires_at, id_token) VALUES ('t', 'a', '2026-11-01', '2099-01-01', 'eyJ')",
	} {
		if _, err := db.ExecContext(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	_ = db.Close()
	s, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if got, err := s.GetSession(ctx, "t"); err != nil || got.UserID != "a" || got.SID != "" {
		t.Fatalf("session = %+v, %v", got, err)
	}
	if err := s.People(idp).RevokeSessions(ctx, "sub-a", "sid-1", time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetSession(ctx, "t"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("after a sign-out of one kipitid session: %v", err)
	}
}
