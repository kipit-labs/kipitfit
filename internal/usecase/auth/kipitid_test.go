package auth

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/social"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

// newKipitidService is newOIDCService connected to kipitid, passwords on.
func newKipitidService(t *testing.T) (*Service, *fakeUsers, *fakeKipitid) {
	t.Helper()
	c, users := newOIDCService(t, true)
	k := &fakeKipitid{}
	c.oidc.Kipitid, c.oidc.ClientID = k, "kipitfit"
	return c, users, k
}

// person is someone of kipitid's world the sync made, who never signed in here.
func person(t *testing.T, users *fakeUsers, subject, name string) domain.User {
	t.Helper()
	u, err := users.CreateUser(context.Background(), domain.User{Name: name, Issuer: "https://id.example.com", Subject: subject})
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// Connected, kipitid holds the name, language, unit and visibility: they are edited there and come only from the
// sync, so they are refused here; the plates and notifications stay kipitfit's. Its account page is where to go, and
// it links back here.
func TestUpdateMeAtKipitid(t *testing.T) {
	ctx := context.Background()
	c, users, _ := newKipitidService(t)
	me, token, err := c.SignInOIDC(ctx, ana)
	if err != nil {
		t.Fatal(err)
	}
	if st, err := c.AuthState(ctx, token); err != nil || st.Account != "https://id.example.com/account?from=kipitfit" {
		t.Errorf("state = %+v, %v", st, err)
	}
	name, lang, unit, vis := "Ana B", "fr", domain.UnitLb, social.VisibilityPublic
	plates := domain.Plates{BarG: 20000, PlatesG: []int{10000, 20000}}
	for field, p := range map[string]Profile{
		"name": {Name: &name, Plates: &plates}, "language": {Language: &lang}, "unit": {Unit: &unit}, "visibility": {Visibility: &vis},
	} {
		if _, err := c.UpdateMe(ctx, me, p); !errors.Is(err, ErrProfileAtProvider) {
			t.Errorf("%s = %v", field, err)
		}
	}
	if saved := users.users[me.ID]; saved.Name != "Ana" || saved.Plates != nil {
		t.Errorf("saved %+v", saved)
	}
	got, err := c.UpdateMe(ctx, me, Profile{Plates: &plates})
	if err != nil || got.Plates == nil || got.Plates.PlatesG[0] != 20000 || users.users[me.ID].Plates == nil {
		t.Errorf("plates = %+v, %v", got, err)
	}
	// An account made here, not linked, keeps its profile here.
	local, _, _ := c.Register(ctx, "lo@example.com", "Lo", pw)
	if _, err := c.UpdateMe(ctx, local, Profile{Name: &name}); err != nil || users.users[local.ID].Name != "Ana B" {
		t.Errorf("local = %v, %+v", err, users.users[local.ID])
	}
}

// A person the sync made signs in once as themselves: their email joins them, the same user, unless an account made
// here has it, which they link instead, in that person's place.
func TestSignInOIDCAsPerson(t *testing.T) {
	ctx := context.Background()
	c, users, _ := newKipitidService(t)
	p := person(t, users, ana.Subject, "Ana")
	u, _, err := c.SignInOIDC(ctx, ana)
	if err != nil || u.ID != p.ID || u.Email != "ana@example.com" {
		t.Fatalf("signed in as %+v, %v", u, err)
	}

	c, users, k := newLinkKipitid(t)
	b := person(t, users, bo.Subject, "Bo")
	if _, _, err := c.SignInOIDC(ctx, bo); !errors.Is(err, ErrLinkRequired) {
		t.Fatalf("an account made here has the email: %v", err)
	}
	if users.users[b.ID].Joined() {
		t.Errorf("the person joined: %+v", users.users[b.ID])
	}
	me, _ := users.GetUserByEmail(ctx, "bo@example.com")
	u, _, err = c.LinkOIDC(ctx, bo, pw)
	if err != nil || u.ID != me.ID || len(k.linked) != 1 || k.linked[0] != me.ID {
		t.Fatalf("linked %+v, %v, %v", u, err, k.linked)
	}
	if _, ok := users.users[b.ID]; ok {
		t.Error("the person the sync made is still there")
	}
	eve := person(t, users, "sub-eve", "Eve")
	if _, _, err := c.SignInOIDC(ctx, Identity{Subject: "sub-eve", Email: "admin@example.com"}); !errors.Is(err, ErrLinkRequired) {
		t.Errorf("eve: %v", err)
	}
	if _, _, err := c.SignInOIDC(ctx, Identity{Subject: "sub-eve", Email: "bo@example.com"}); !errors.Is(err, ErrOIDCEmailTaken) {
		t.Errorf("an email kipitid signs in as bo: %v", err)
	}
	if _, _, err := c.SignInOIDC(ctx, Identity{Subject: "sub-eve", Email: "nope"}); !errors.Is(err, ErrOIDCEmailMissing) {
		t.Errorf("no email: %v", err)
	}
	if users.users[eve.ID].Joined() {
		t.Errorf("eve joined: %+v", users.users[eve.ID])
	}
}

// newLinkKipitid is newLinkService connected to kipitid.
func newLinkKipitid(t *testing.T) (*Service, *fakeUsers, *fakeKipitid) {
	c, users, _ := newLinkService(t, false)
	k := &fakeKipitid{}
	c.oidc.Kipitid = k
	return c, users, k
}

// kipitid not taking the account's friendships keeps the link but starts no session: the sync keeps the
// account current meanwhile, and the next sign-in at the provider finishes the link before any session starts.
func TestLinkFailsAtKipitid(t *testing.T) {
	ctx := context.Background()
	c, users, k := newLinkKipitid(t)
	me, _ := users.GetUserByEmail(ctx, "bo@example.com")
	k.err = errors.New("down")
	if _, _, err := c.LinkOIDC(ctx, bo, pw); !errors.Is(err, domain.ErrKipitid) {
		t.Fatalf("link = %v", err)
	}
	if got := users.users[me.ID]; got.Subject != bo.Subject || got.PasswordHash != "" || !got.LinkOwed {
		t.Errorf("after the failed link: %+v", got)
	}
	sessions := func() int {
		n := 0
		for _, s := range users.sessions {
			if s.UserID == me.ID {
				n++
			}
		}
		return n
	}
	if n := sessions(); n != 0 {
		t.Errorf("%d sessions", n)
	}
	if _, _, err := c.SignInOIDC(ctx, bo); !errors.Is(err, domain.ErrKipitid) || sessions() != 0 {
		t.Errorf("sign-in, kipitid down = %v, %d sessions", err, sessions())
	}
	k.err = nil
	u, token, err := c.SignInOIDC(ctx, bo)
	if err != nil || token == "" || u.ID != me.ID || users.users[me.ID].LinkOwed {
		t.Errorf("sign-in = %+v, %v; %+v", u, err, users.users[me.ID])
	}
	if !slices.Equal(k.linked, []string{me.ID}) {
		t.Errorf("linked = %v", k.linked)
	}
}

// Connected, deleting the account leaves kipitfit: the person stays, not on kipitfit anymore. The only admin may
// leave though people of kipitid are here.
func TestLeaveKipitfit(t *testing.T) {
	ctx := context.Background()
	c, users, _ := newKipitidService(t)
	admin := ana
	admin.Admin = true
	me, token, err := c.SignInOIDC(ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	local, localToken, err := c.Register(ctx, "lo@example.com", "Lo", pw)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.DeleteMe(ctx, local, localToken, pw); err != nil {
		t.Fatal(err)
	}
	if _, ok := users.users[local.ID]; ok {
		t.Error("an account made here is deleted")
	}
	person(t, users, "sub-bo", "Bo")
	if err := c.DeleteMe(ctx, me, token, ""); err != nil {
		t.Fatal(err)
	}
	if got, ok := users.users[me.ID]; !ok || got.Joined() || got.Subject != ana.Subject {
		t.Errorf("after leaving: %+v, %v", got, ok)
	}
}

// A first sign-in racing the sync, which makes the person meanwhile: they are that person, on kipitfit.
func TestSignInOIDCRacesSync(t *testing.T) {
	c, users, _ := newKipitidService(t)
	c.users = &syncRace{fakeUsers: users}
	u, _, err := c.SignInOIDC(context.Background(), ana)
	if err != nil || u.Email != "ana@example.com" || len(users.users) != 1 || !users.users[u.ID].Joined() {
		t.Errorf("signed in as %+v, %v; users %+v", u, err, users.users)
	}
}

// syncRace makes the person of the user about to be made, as kipitid's sync running alongside would.
type syncRace struct{ *fakeUsers }

func (r *syncRace) CreateUser(ctx context.Context, u domain.User) (domain.User, error) {
	_, _ = r.fakeUsers.CreateUser(ctx, domain.User{Name: u.Name, Issuer: u.Issuer, Subject: u.Subject})
	return r.fakeUsers.CreateUser(ctx, u)
}

// A sync landing between the read back and the save of kipitfit's own settings isn't undone: the save writes
// those settings only.
func TestUpdateMeKeepsSyncedFields(t *testing.T) {
	ctx := context.Background()
	c, users, _ := newKipitidService(t)
	me, _, err := c.SignInOIDC(ctx, ana)
	if err != nil {
		t.Fatal(err)
	}
	c.users = &syncAfterRead{fakeUsers: users, name: "Ana from trek"}
	plates := domain.Plates{BarG: 20000, PlatesG: []int{10000}}
	if _, err := c.UpdateMe(ctx, me, Profile{Plates: &plates}); err != nil {
		t.Fatal(err)
	}
	if saved := users.users[me.ID]; saved.Name != "Ana from trek" || saved.Plates == nil {
		t.Errorf("saved %+v", saved)
	}
}

// syncAfterRead renames the user right after it's read, as kipitid's sync running alongside would.
type syncAfterRead struct {
	*fakeUsers
	name string
}

func (r *syncAfterRead) GetUser(ctx context.Context, id string) (domain.User, error) {
	u, err := r.fakeUsers.GetUser(ctx, id)
	synced := r.users[id]
	synced.Name = r.name
	r.users[id] = synced
	return u, err
}

// Someone of kipitid's world not on kipitfit yet isn't a member: no one makes them admin.
func TestMakeAdminRefusesPerson(t *testing.T) {
	ctx := context.Background()
	c, users, _ := newKipitidService(t)
	admin, _, err := c.SignInOIDC(ctx, ana)
	if err != nil {
		t.Fatal(err)
	}
	admin.IsAdmin = true
	cy := person(t, users, "sub-cy", "Cy")
	if err := c.MakeAdmin(ctx, admin, cy.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("MakeAdmin(person) = %v, want ErrNotFound", err)
	}
	if users.users[cy.ID].IsAdmin {
		t.Error("the person is admin")
	}
}

// The accounts linked before kipitfit knew kipitid send kipitid their friendships once connected; one kipitid
// doesn't take stays owed.
func TestFinishLinks(t *testing.T) {
	ctx := context.Background()
	c, users, k := newKipitidService(t)
	ana, _ := users.CreateUser(ctx, domain.User{Email: "ana@b.c", Name: "Ana", Issuer: "https://id.example.com", Subject: "sub-ana",
		Visibility: social.VisibilityPrivate, LinkOwed: true})
	bo, _ := users.CreateUser(ctx, domain.User{Email: "bo@b.c", Name: "Bo", Issuer: "https://id.example.com", Subject: "sub-bo"})
	if err := c.FinishLinks(ctx); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(k.linked, []string{ana.ID}) {
		t.Errorf("linked = %v", k.linked)
	}
	if users.users[ana.ID].LinkOwed || users.users[bo.ID].LinkOwed {
		t.Errorf("owed: %+v", users.users)
	}

	cy, _ := users.CreateUser(ctx, domain.User{Email: "cy@b.c", Name: "Cy", Issuer: "https://id.example.com", Subject: "sub-cy", LinkOwed: true})
	k.err = errors.New("down")
	if err := c.FinishLinks(ctx); err == nil || !users.users[cy.ID].LinkOwed {
		t.Errorf("kipitid down = %v, %+v", err, users.users[cy.ID])
	}
}

// A sign-in kipitid made before it signed the user out everywhere, or while it bans them, starts no session: one held
// meanwhile (waiting to link, say) is signed out too, and so is a session one started anyway. A ban ends the sessions
// from before it for good: lifting it lets the person sign in again.
func TestSignInOIDCAfterSignOut(t *testing.T) {
	ctx := context.Background()
	c, users, _ := newKipitidService(t)
	me, token, err := c.SignInOIDC(ctx, ana)
	if err != nil {
		t.Fatal(err)
	}
	held := ana
	held.AuthTime = time.Now().Add(-time.Minute)
	u := users.users[me.ID]
	u.SessionsRevokedAt = time.Now().Add(-30 * time.Second)
	users.users[me.ID] = u
	if _, _, err := c.SignInOIDC(ctx, held); !errors.Is(err, ErrSignInRevoked) {
		t.Errorf("held past the sign-out = %v", err)
	}
	// One that started anyway, its sign-in finished after the sync's revoke ran: it ends at its first use.
	_ = users.CreateSession(ctx, domain.Session{TokenHash: hashToken("held"), UserID: me.ID, IDToken: "id-token-held",
		AuthAt: held.AuthTime, ExpiresAt: time.Now().Add(time.Hour)})
	if _, err := c.Authenticate(ctx, "held", ""); !errors.Is(err, ErrSignedOut) {
		t.Errorf("a session held past the sign-out = %v", err)
	}
	if _, ok := users.sessions[hashToken("held")]; ok {
		t.Error("the session held past the sign-out is kept")
	}
	again := ana
	again.AuthTime = time.Now().Add(-time.Second)
	if _, _, err := c.SignInOIDC(ctx, again); err != nil {
		t.Errorf("after = %v", err)
	}
	if _, err := c.Authenticate(ctx, token, ""); err != nil {
		t.Errorf("a session from after the sign-out = %v", err)
	}
	u.Banned = true
	users.users[me.ID] = u
	if _, _, err := c.SignInOIDC(ctx, again); !errors.Is(err, ErrSignInRevoked) {
		t.Errorf("banned = %v", err)
	}
	if _, err := c.Authenticate(ctx, token, ""); !errors.Is(err, ErrSignedOut) {
		t.Errorf("a session from before the ban = %v", err)
	}
	u.Banned = false
	users.users[me.ID] = u
	if _, err := c.Authenticate(ctx, token, ""); !errors.Is(err, ErrSignedOut) {
		t.Errorf("a session from before the ban, lifted = %v", err)
	}
	if _, _, err := c.SignInOIDC(ctx, again); err != nil {
		t.Errorf("signing in, the ban lifted = %v", err)
	}
}

// A link held past a sign-out everywhere of the person kipitid's sync made is refused before it links anything.
func TestLinkHeldPastSignOut(t *testing.T) {
	ctx := context.Background()
	c, users, k := newLinkKipitid(t)
	me, _ := users.GetUserByEmail(ctx, "bo@example.com")
	p := person(t, users, bo.Subject, "Bo")
	p.SessionsRevokedAt = time.Now().Add(-30 * time.Second)
	users.users[p.ID] = p
	held := bo
	held.AuthTime = time.Now().Add(-time.Minute)
	if _, _, err := c.LinkOIDC(ctx, held, pw); !errors.Is(err, ErrSignInRevoked) {
		t.Fatalf("link = %v", err)
	}
	if got := users.users[me.ID]; got.Subject != "" || got.PasswordHash == "" || len(k.linked) != 0 {
		t.Errorf("after: %+v, linked %v", got, k.linked)
	}
	fresh := bo
	fresh.AuthTime = time.Now().Add(-time.Second)
	if _, _, err := c.LinkOIDC(ctx, fresh, pw); err != nil {
		t.Errorf("fresh = %v", err)
	}
}

// kipitid's groups make the admins at each sign-in: its only admin here may leave kipitfit though members remain,
// kipitid names the next.
func TestKipitidAdminLeaves(t *testing.T) {
	ctx := context.Background()
	c, users, _ := newKipitidService(t)
	admin := ana
	admin.Admin = true
	me, token, err := c.SignInOIDC(ctx, admin)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := c.SignInOIDC(ctx, Identity{Subject: "sub-cy", Email: "cy@example.com", Name: "Cy"}); err != nil {
		t.Fatal(err)
	}
	if err := c.DeleteMe(ctx, me, token, ""); err != nil {
		t.Fatalf("leave = %v", err)
	}
	if got := users.users[me.ID]; got.Joined() {
		t.Errorf("after leaving: %+v", got)
	}
}

// A link tells the store whether the provider is kipitid, whose profile becomes the account's: only then may the
// account's workouts keep its visibility.
func TestLinkSaysKipitid(t *testing.T) {
	ctx := context.Background()
	for _, kipitid := range []bool{true, false} {
		c, users, _ := newLinkService(t, false)
		if kipitid {
			c.oidc.Kipitid = &fakeKipitid{}
		}
		me, _ := users.GetUserByEmail(ctx, "bo@example.com")
		if _, _, err := c.LinkOIDC(ctx, bo, pw); err != nil {
			t.Fatal(err)
		}
		if got, ok := users.atKipitid[me.ID]; !ok || got != kipitid {
			t.Errorf("kipitid %v: the link said %v", kipitid, got)
		}
	}
}

// An account the provider makes while it isn't kipitid keeps its own profile, which it owes kipitid should the
// provider become kipitid; one kipitid makes owes nothing.
func TestOIDCUserOwesKipitid(t *testing.T) {
	ctx := context.Background()
	c, users := newOIDCService(t, true)
	if u, _, err := c.SignInOIDC(ctx, ana); err != nil || !users.users[u.ID].LinkOwed {
		t.Errorf("not kipitid = %+v, %v", users.users[u.ID], err)
	}
	c, users, _ = newKipitidService(t)
	if u, _, err := c.SignInOIDC(ctx, ana); err != nil || users.users[u.ID].LinkOwed {
		t.Errorf("kipitid = %+v, %v", users.users[u.ID], err)
	}
}
