package sqlite

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/social"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

// kipitid's people land as users with no email until they sign in here, keyed by issuer and subject; kipitid's
// fields of a user who signed in follow kipitid's.
func TestPeopleUpsert(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	p := s.People(idp)
	ana, _ := s.CreateUser(ctx, domain.User{Email: "ana@b.c", Name: "Ana", Issuer: idp, Subject: "sub-ana"})
	for _, u := range []client.User{
		{Subject: "sub-ana", Name: "Ana B", Language: "fr", Unit: "lb", Visibility: social.VisibilityPublic},
		{Subject: "sub-bo", Name: "Bo", Unit: "kg", Visibility: social.VisibilityFriends},
		{Subject: "sub-cy", Name: "Cy"}, // no unit nor visibility: the defaults
	} {
		if err := p.UpsertUser(ctx, u); err != nil {
			t.Fatal(err)
		}
	}
	if err := p.UpsertUser(ctx, client.User{Subject: "sub-bo", Name: "Bo B", Unit: "kg", Visibility: social.VisibilityPrivate}); err != nil {
		t.Fatal(err)
	}
	got, _ := s.GetUser(ctx, ana.ID)
	if got.Name != "Ana B" || got.Language != "fr" || got.Unit != domain.UnitLb || got.Visibility != social.VisibilityPublic || got.Email != "ana@b.c" {
		t.Errorf("ana = %+v", got)
	}
	bo, err := s.GetUserBySubject(ctx, idp, "sub-bo")
	if err != nil || bo.Name != "Bo B" || bo.Email != "" || bo.Visibility != social.VisibilityPrivate || bo.Joined() {
		t.Errorf("bo = %+v, %v", bo, err)
	}
	if cy, _ := s.GetUserBySubject(ctx, idp, "sub-cy"); cy.Unit != domain.UnitKg || cy.Visibility != social.VisibilityFriends {
		t.Errorf("cy = %+v", cy)
	}
	if n, _ := s.CountUsers(ctx); n != 1 {
		t.Errorf("CountUsers = %d: only those on kipitfit count", n)
	}
	if us, _ := s.ListUsers(ctx); len(us) != 3 {
		t.Errorf("ListUsers = %+v", us)
	}

	if id, err := p.UserID(ctx, "sub-bo"); err != nil || id != bo.ID {
		t.Errorf("UserID = %q, %v", id, err)
	}
	if sub, err := p.Subject(ctx, bo.ID); err != nil || sub != "sub-bo" {
		t.Errorf("Subject = %q, %v", sub, err)
	}
	local, _ := s.CreateUser(ctx, domain.User{Email: "local@b.c", PasswordHash: "h"})
	other, _ := s.CreateUser(ctx, domain.User{Email: "o@b.c", Issuer: "https://other.example", Subject: "sub-o"})
	for _, id := range []string{local.ID, other.ID, "nobody"} {
		if _, err := p.Subject(ctx, id); !errors.Is(err, social.ErrNotFound) {
			t.Errorf("Subject(%s): %v", id, err)
		}
	}
	if _, err := p.UserID(ctx, "sub-o"); !errors.Is(err, social.ErrNotFound) {
		t.Errorf("another issuer's subject: %v", err)
	}
	// In subject order, whatever the order they came in: the first sync's import reads them in this order.
	if err := p.UpsertUser(ctx, client.User{Subject: "sub-0", Name: "Zero"}); err != nil {
		t.Fatal(err)
	}
	subs, err := p.Subjects(ctx)
	if err != nil || !slices.Equal(subs, []string{"sub-0", "sub-ana", "sub-bo", "sub-cy"}) {
		t.Errorf("Subjects = %v, %v", subs, err)
	}
}

// A language, unit or visibility kipitfit doesn't know (one kipitid added since, say) takes its default rather than
// stalling the sync, which every link waits on: no language, kg, and private, the strictest.
func TestPeopleUpsertUnknownValues(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	p := s.People(idp)
	if err := p.UpsertUser(ctx, client.User{Subject: "sub-ana", Name: "Ana", Language: "de", Unit: "st", Visibility: "unlisted"}); err != nil {
		t.Fatal(err)
	}
	id, _ := p.UserID(ctx, "sub-ana")
	if u, _ := s.GetUser(ctx, id); u.Language != "" || u.Unit != domain.UnitKg || u.Visibility != social.VisibilityPrivate {
		t.Errorf("ana = %+v", u)
	}
}

// A deleted person goes with everything of theirs; a revoke ends only their sessions made before it.
func TestPeopleDeleteAndRevoke(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	p := s.People(idp)
	ana, _ := s.CreateUser(ctx, domain.User{Email: "ana@b.c", Issuer: idp, Subject: "sub-ana"})
	bo, _ := s.CreateUser(ctx, domain.User{Email: "bo@b.c", Issuer: idp, Subject: "sub-bo"})
	if err := s.CreateFriendship(ctx, social.Friendship{RequesterID: ana.ID, AddresseeID: bo.ID, CreatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Hour)
	for hash, u := range map[string]string{"ana-1": ana.ID, "bo-1": bo.ID} {
		_ = s.CreateSession(ctx, domain.Session{TokenHash: hash, UserID: u, ExpiresAt: time.Now().Add(time.Hour)})
	}
	if _, err := s.db.NewUpdate().Model((*sessionRow)(nil)).Set("created_at = ?", stamp(old)).Where("token_hash = 'ana-1'").Exec(ctx); err != nil {
		t.Fatal(err)
	}
	_ = s.CreateSession(ctx, domain.Session{TokenHash: "ana-2", UserID: ana.ID, ExpiresAt: time.Now().Add(time.Hour)})
	if err := p.RevokeSessions(ctx, "sub-ana", old.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetSession(ctx, "ana-1"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("the session before: %v", err)
	}
	for _, hash := range []string{"ana-2", "bo-1"} {
		if _, err := s.GetSession(ctx, hash); err != nil {
			t.Errorf("%s: %v", hash, err)
		}
	}
	if err := p.RevokeSessions(ctx, "sub-nobody", time.Now()); err != nil {
		t.Errorf("revoking no one: %v", err)
	}

	if err := p.DeleteUser(ctx, "sub-bo"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetUser(ctx, bo.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("bo: %v", err)
	}
	if cs, _ := s.ListConnections(ctx, ana.ID); len(cs) != 0 {
		t.Errorf("ana's connections = %+v", cs)
	}
	if err := p.DeleteUser(ctx, "sub-bo"); err != nil {
		t.Errorf("deleting no one: %v", err)
	}
}

// The cursor starts at zero, and keeps what was set.
func TestPeopleCursor(t *testing.T) {
	ctx := context.Background()
	p := newStore(t).People(idp)
	if c, err := p.Cursor(ctx); err != nil || c != (client.Cursor{}) {
		t.Fatalf("first cursor = %+v, %v", c, err)
	}
	want := client.Cursor{Epoch: "e1", Seq: 1764417600000000}
	if err := p.SetCursor(ctx, want); err != nil {
		t.Fatal(err)
	}
	if c, err := p.Cursor(ctx); err != nil || c != want {
		t.Errorf("cursor = %+v, %v", c, err)
	}
}

// A person kipitid made signs in here once: their email joins them, unless another account has it.
func TestJoinUser(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	p := s.People(idp)
	_ = p.UpsertUser(ctx, client.User{Subject: "sub-bo", Name: "Bo"})
	bo, _ := s.GetUserBySubject(ctx, idp, "sub-bo")
	_, _ = s.CreateUser(ctx, domain.User{Email: "taken@b.c", PasswordHash: "h"})
	if err := s.JoinUser(ctx, bo.ID, "taken@b.c"); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("a taken email: %v", err)
	}
	if err := s.JoinUser(ctx, bo.ID, "bo@b.c"); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.GetUser(ctx, bo.ID); got.Email != "bo@b.c" || !got.Joined() {
		t.Errorf("bo = %+v", got)
	}
	if err := s.JoinUser(ctx, bo.ID, "bo2@b.c"); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("joined twice: %v", err)
	}
	if err := s.JoinUser(ctx, "nobody", "x@b.c"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("no one: %v", err)
	}
}

// Leaving kipitfit takes everything of the user's but what kipitid owns: their row, back to not on kipitfit yet, and
// their friendships.
func TestLeaveUser(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	p := s.People(idp)
	ana, _ := s.CreateUser(ctx, domain.User{Email: "ana@b.c", Name: "Ana", Issuer: idp, Subject: "sub-ana", IsAdmin: true, Unit: domain.UnitLb,
		Visibility: social.VisibilityPublic, Plates: &domain.Plates{BarG: 20000, PlatesG: []int{20000}}})
	_ = p.UpsertUser(ctx, client.User{Subject: "sub-bo", Name: "Bo"})
	_ = p.UpsertUser(ctx, client.User{Subject: "sub-cy", Name: "Cy"})
	bo, _ := p.UserID(ctx, "sub-bo")
	cy, _ := p.UserID(ctx, "sub-cy")
	at := time.Date(2026, 11, 20, 18, 0, 0, 0, time.UTC)
	_ = s.CreateFriendship(ctx, social.Friendship{RequesterID: ana.ID, AddresseeID: bo, CreatedAt: at})
	_ = s.AcceptFriendship(ctx, ana.ID, bo, at.Add(time.Hour))
	_ = s.CreateFriendship(ctx, social.Friendship{RequesterID: cy, AddresseeID: ana.ID, CreatedAt: at})
	// A friend made here and never linked: kipitid doesn't know them, the friendship goes with the account.
	lo, _ := s.CreateUser(ctx, domain.User{Email: "lo@b.c", Name: "Lo", PasswordHash: "h"})
	_ = s.CreateFriendship(ctx, social.Friendship{RequesterID: lo.ID, AddresseeID: ana.ID, CreatedAt: at})
	w := workoutOf(t, s)(ana.ID, "")
	_ = s.CreateSession(ctx, domain.Session{TokenHash: "ana", UserID: ana.ID, ExpiresAt: time.Now().Add(time.Hour)})

	if err := s.LeaveUser(ctx, ana.ID); err != nil {
		t.Fatal(err)
	}
	got, err := s.GetUser(ctx, ana.ID)
	if err != nil || got.Joined() || got.IsAdmin || got.Plates != nil || got.Name != "Ana" || got.Unit != domain.UnitLb ||
		got.Visibility != social.VisibilityPublic || got.Subject != "sub-ana" {
		t.Errorf("ana = %+v, %v", got, err)
	}
	if _, err := s.FindWorkout(ctx, w); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("her workout: %v", err)
	}
	if _, err := s.GetSession(ctx, "ana"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("her session: %v", err)
	}
	if f, err := s.GetFriendship(ctx, ana.ID, bo); err != nil || !f.Accepted || f.RequesterID != ana.ID || !f.CreatedAt.Equal(at) {
		t.Errorf("ana and bo = %+v, %v", f, err)
	}
	if f, err := s.GetFriendship(ctx, ana.ID, cy); err != nil || f.Accepted || f.RequesterID != cy {
		t.Errorf("cy's request = %+v, %v", f, err)
	}
	if f, err := s.GetFriendship(ctx, ana.ID, lo.ID); err == nil {
		t.Errorf("lo's request = %+v", f)
	}
	if id, _ := p.UserID(ctx, "sub-ana"); id != ana.ID {
		t.Errorf("her subject is %q's", id)
	}
	if err := s.LeaveUser(ctx, "nobody"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("no one: %v", err)
	}
}

// Linking takes the place of the person kipitid's sync made for the subject; undone, the account is its own again.
// Dropping the credentials is a step of its own, once kipitid took the account's friendships.
func TestLinkSubjectOverPerson(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	p := s.People(idp)
	_ = p.UpsertUser(ctx, client.User{Subject: "sub-ana", Name: "Ana"})
	ana, _ := s.CreateUser(ctx, domain.User{Email: "ana@b.c", PasswordHash: "h"})
	if err := s.LinkSubject(ctx, ana.ID, idp, "sub-ana", true); err != nil {
		t.Fatal(err)
	}
	if id, _ := p.UserID(ctx, "sub-ana"); id != ana.ID {
		t.Errorf("sub-ana is %q's", id)
	}
	if us, _ := s.ListUsers(ctx); len(us) != 1 {
		t.Errorf("users = %+v", us)
	}
	if got, _ := s.GetUser(ctx, ana.ID); got.PasswordHash != "h" {
		t.Errorf("linked, the password stays until dropped: %+v", got)
	}
}

// The people of a user's connections who aren't on kipitfit yet.
func TestNotJoinedConnections(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	p := s.People(idp)
	ana := personOf(t, s)("Ana", social.VisibilityFriends)
	bo := personOf(t, s)("Bo", social.VisibilityFriends)
	_ = p.UpsertUser(ctx, client.User{Subject: "sub-cy", Name: "Cy"})
	_ = p.UpsertUser(ctx, client.User{Subject: "sub-di", Name: "Di"})
	cy, _ := p.UserID(ctx, "sub-cy")
	di, _ := p.UserID(ctx, "sub-di")
	for _, other := range []string{bo, cy} {
		_ = s.CreateFriendship(ctx, social.Friendship{RequesterID: other, AddresseeID: ana, CreatedAt: time.Now()})
	}
	_ = s.CreateFriendship(ctx, social.Friendship{RequesterID: di, AddresseeID: bo, CreatedAt: time.Now()})
	if got, err := s.NotJoinedConnections(ctx, ana); err != nil || !slices.Equal(got, []string{cy}) {
		t.Errorf("ana's = %v, %v", got, err)
	}
}

// Linking moves the friendships of the person the sync made onto the account, in the same transaction: where the
// account has its own with the same person, accepted wins over pending.
func TestLinkSubjectMovesFriendships(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	p := s.People(idp)
	for _, sub := range []string{"sub-ana", "sub-bo", "sub-cy", "sub-di"} {
		_ = p.UpsertUser(ctx, client.User{Subject: sub, Name: sub})
	}
	id := func(sub string) string { i, _ := p.UserID(ctx, sub); return i }
	person, bo, cy, di := id("sub-ana"), id("sub-bo"), id("sub-cy"), id("sub-di")
	at := time.Date(2026, 11, 20, 18, 0, 0, 0, time.UTC)
	befriend := func(from, to string, accepted bool) {
		t.Helper()
		if err := s.CreateFriendship(ctx, social.Friendship{RequesterID: from, AddresseeID: to, CreatedAt: at}); err != nil {
			t.Fatal(err)
		}
		if accepted {
			_ = s.AcceptFriendship(ctx, from, to, at.Add(time.Hour))
		}
	}
	ana, _ := s.CreateUser(ctx, domain.User{Email: "ana@b.c", PasswordHash: "h"})
	befriend(person, bo, true)  // kipitid's only
	befriend(cy, person, true)  // accepted at kipitid, pending here: accepted wins
	befriend(ana.ID, cy, false) //
	befriend(person, di, false) // pending at kipitid, accepted here: accepted stays
	befriend(di, ana.ID, true)  //
	if err := s.LinkSubject(ctx, ana.ID, idp, "sub-ana", true); err != nil {
		t.Fatal(err)
	}
	for other, want := range map[string]social.Friendship{
		bo: {RequesterID: ana.ID, AddresseeID: bo, Accepted: true},
		cy: {RequesterID: cy, AddresseeID: ana.ID, Accepted: true},
		di: {RequesterID: di, AddresseeID: ana.ID, Accepted: true},
	} {
		f, err := s.GetFriendship(ctx, ana.ID, other)
		if err != nil || f.RequesterID != want.RequesterID || f.Accepted != want.Accepted || !f.CreatedAt.Equal(at) {
			t.Errorf("with %s: %+v, %v", other, f, err)
		}
	}
	if _, err := s.GetUser(ctx, person); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("the person: %v", err)
	}
}

// A link takes kipitid's profile, the person's the sync made, and owes kipitid the account's friendships until it's
// settled; the sync writes kipitid's profile meanwhile too.
func TestLinkTakesKipitidProfile(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	p := s.People(idp)
	if err := p.UpsertUser(ctx, client.User{Subject: "sub-ana", Name: "Ana K", Language: "en", Unit: "lb", Visibility: social.VisibilityPublic}); err != nil {
		t.Fatal(err)
	}
	ana, _ := s.CreateUser(ctx, domain.User{Email: "ana@b.c", Name: "Ana", Language: "fr", PasswordHash: "h",
		Visibility: social.VisibilityPrivate})
	bo, _ := s.CreateUser(ctx, domain.User{Email: "bo@b.c", Name: "Bo", PasswordHash: "h", Visibility: social.VisibilityPrivate})
	for id, subject := range map[string]string{ana.ID: "sub-ana", bo.ID: "sub-bo"} {
		if err := s.LinkSubject(ctx, id, idp, subject, true); err != nil {
			t.Fatal(err)
		}
	}
	got, _ := s.GetUser(ctx, ana.ID)
	if !got.LinkOwed || got.Name != "Ana K" || got.Language != "en" || got.Unit != domain.UnitLb || got.Visibility != social.VisibilityPublic {
		t.Errorf("ana linked = %+v", got)
	}
	if owed, err := s.OwedLinks(ctx, idp); err != nil || len(owed) != 2 {
		t.Errorf("owed = %+v, %v", owed, err)
	}

	// Bo, linked before the sync knew him, takes kipitid's profile from it, owed or not.
	if err := p.UpsertUser(ctx, client.User{Subject: "sub-bo", Name: "Bo K", Unit: "lb", Visibility: social.VisibilityPublic}); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.GetUser(ctx, bo.ID); !got.LinkOwed || got.Name != "Bo K" || got.Unit != domain.UnitLb || got.Visibility != social.VisibilityPublic {
		t.Errorf("bo owed = %+v", got)
	}
	if err := s.SettleLink(ctx, bo.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.GetUser(ctx, bo.ID); got.LinkOwed {
		t.Errorf("bo settled = %+v", got)
	}
	if owed, _ := s.OwedLinks(ctx, idp); len(owed) != 1 || owed[0].ID != ana.ID {
		t.Errorf("owed = %+v", owed)
	}
	if owed, _ := s.OwedLinks(ctx, "https://other.example"); len(owed) != 0 {
		t.Errorf("owed elsewhere = %+v", owed)
	}
}

// kipitid's bans and sign-outs everywhere stay on the user, for the sign-ins kipitid made before them: the last
// sign-out wins, and a link takes the person's.
func TestPeopleKeepsSignOuts(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	p := s.People(idp)
	at := time.Date(2026, 11, 20, 18, 0, 0, 0, time.UTC)
	ana, _ := s.CreateUser(ctx, domain.User{Email: "ana@b.c", Issuer: idp, Subject: "sub-ana"})
	if err := p.RevokeSessions(ctx, "sub-ana", at); err != nil {
		t.Fatal(err)
	}
	if err := p.RevokeSessions(ctx, "sub-ana", at.Add(-time.Hour)); err != nil {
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
	if err := p.UpsertUser(ctx, client.User{Subject: "sub-ana", Name: "Ana"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.GetUser(ctx, ana.ID); got.Banned || !got.SessionsRevokedAt.Equal(at) {
		t.Errorf("ana unbanned = %+v", got)
	}

	later := at.Add(time.Hour)
	if err := p.UpsertUser(ctx, client.User{Subject: "sub-bo", Name: "Bo", Banned: true, SessionsRevokedAt: &later}); err != nil {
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

// kipitid's visibility becomes the account's once linked: the workouts that followed the account's keep it only
// when kipitid's is wider, or not known yet, so the link shows them to no one new; same or narrower, they keep
// following it. Another provider leaves the profile here: they follow it. Their own on a workout stays.
func TestLinkKeepsWorkoutVisibility(t *testing.T) {
	ctx := context.Background()
	friends, private, public := social.VisibilityFriends, social.VisibilityPrivate, social.VisibilityPublic
	for _, tc := range []struct {
		name    string
		kipitid bool
		theirs  social.Visibility // "": no person yet
		want    social.Visibility // the followed workout's after the link
	}{
		{"wider at kipitid", true, public, friends},
		{"same at kipitid", true, friends, ""},
		{"narrower at kipitid", true, private, ""},
		{"not known yet", true, "", friends},
		{"another provider", false, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newStore(t)
			workout := workoutOf(t, s)
			if tc.theirs != "" {
				if err := s.People(idp).UpsertUser(ctx, client.User{Subject: "sub-ana", Name: "Ana K", Visibility: tc.theirs}); err != nil {
					t.Fatal(err)
				}
			}
			ana, _ := s.CreateUser(ctx, domain.User{Email: "ana@b.c", Name: "Ana", PasswordHash: "h", Visibility: friends})
			followed, own := workout(ana.ID, ""), workout(ana.ID, public)
			if err := s.LinkSubject(ctx, ana.ID, idp, "sub-ana", tc.kipitid); err != nil {
				t.Fatal(err)
			}
			for id, want := range map[string]social.Visibility{followed: tc.want, own: public} {
				if w, err := s.GetWorkout(ctx, ana.ID, id); err != nil || w.Visibility != want {
					t.Errorf("%s: %q, %v; want %q", id, w.Visibility, err, want)
				}
			}
		})
	}
}

// A link made before kipitfit knew kipitid gets kipitid's profile from the sync: the workouts that followed the
// account's visibility keep it when kipitid's is wider, and only while the link is owed.
func TestSyncKeepsOwedWorkoutVisibility(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	p := s.People(idp)
	workout := workoutOf(t, s)
	user := func(name string, v social.Visibility) string {
		u, _ := s.CreateUser(ctx, domain.User{Email: name + "@b.c", Name: name, PasswordHash: "h", Visibility: v})
		if err := s.LinkSubject(ctx, u.ID, idp, "sub-"+name, false); err != nil {
			t.Fatal(err)
		}
		return u.ID
	}
	ana, bo, cy := user("ana", social.VisibilityPrivate), user("bo", social.VisibilityPublic), user("cy", social.VisibilityPrivate)
	if err := s.SettleLink(ctx, cy); err != nil {
		t.Fatal(err)
	}
	ws := map[string]string{ana: workout(ana, ""), bo: workout(bo, ""), cy: workout(cy, "")}
	for _, sub := range []string{"sub-ana", "sub-bo", "sub-cy"} {
		if err := p.UpsertUser(ctx, client.User{Subject: sub, Name: sub, Visibility: social.VisibilityFriends}); err != nil {
			t.Fatal(err)
		}
	}
	for id, want := range map[string]social.Visibility{ana: social.VisibilityPrivate, bo: "", cy: ""} {
		if w, err := s.GetWorkout(ctx, id, ws[id]); err != nil || w.Visibility != want {
			t.Errorf("%s: %q, %v; want %q", id, w.Visibility, err, want)
		}
	}
	if u, _ := s.GetUser(ctx, ana); u.Visibility != social.VisibilityFriends {
		t.Errorf("ana = %+v", u)
	}
}
