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
	k := &fakeKipitid{users: users}
	c.oidc.Kipitid = k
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

// Connected, kipitid holds the name, language, unit and visibility: they go there, and come back by the sync; the
// plates and notifications stay kipitfit's.
func TestUpdateMeAtKipitid(t *testing.T) {
	ctx := context.Background()
	c, users, k := newKipitidService(t)
	me, _, err := c.SignInOIDC(ctx, ana)
	if err != nil {
		t.Fatal(err)
	}
	name, unit, vis := " Ana B ", domain.UnitLb, social.VisibilityPublic
	plates := domain.Plates{BarG: 20000, PlatesG: []int{10000, 20000}}
	got, err := c.UpdateMe(ctx, me, Profile{Name: &name, Unit: &unit, Visibility: &vis, Plates: &plates})
	if err != nil {
		t.Fatal(err)
	}
	if len(k.profiles) != 1 || *k.profiles[0].Name != "Ana B" || *k.profiles[0].Unit != unit || *k.profiles[0].Visibility != vis ||
		k.profiles[0].Language != nil {
		t.Errorf("sent %+v", k.profiles)
	}
	if got.Name != "Ana B" || got.Unit != unit || got.Plates == nil || got.Plates.PlatesG[0] != 20000 {
		t.Errorf("read back %+v", got)
	}
	if saved := users.users[me.ID]; saved.Plates == nil || saved.Name != "Ana B" {
		t.Errorf("saved %+v", saved)
	}

	// Only kipitfit's own settings: kipitid isn't asked.
	if _, err := c.UpdateMe(ctx, got, Profile{Plates: &plates}); err != nil || len(k.profiles) != 1 {
		t.Errorf("plates only: %v, sent %d", err, len(k.profiles))
	}
	// kipitid down: nothing changes here either.
	k.err = errors.New("down")
	again := "Ana C"
	if _, err := c.UpdateMe(ctx, got, Profile{Name: &again, Plates: &domain.Plates{BarG: 15000, PlatesG: []int{5000}}}); !errors.Is(err, domain.ErrKipitid) {
		t.Errorf("kipitid down = %v", err)
	}
	if saved := users.users[me.ID]; saved.Name != "Ana B" || saved.Plates.BarG != 20000 {
		t.Errorf("saved %+v", saved)
	}
	// An account made here, not linked, keeps its profile here.
	local, _, _ := c.Register(ctx, "lo@example.com", "Lo", pw)
	if _, err := c.UpdateMe(ctx, local, Profile{Name: &again}); err != nil || users.users[local.ID].Name != "Ana C" {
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
	k := &fakeKipitid{users: users}
	c.oidc.Kipitid = k
	return c, users, k
}

// kipitid not taking the account's profile or friendships keeps the link but starts no session: the sync keeps the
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
	if !slices.Equal(k.calls, []string{"profile " + me.ID, "linked " + me.ID}) {
		t.Errorf("calls = %v", k.calls)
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
	synced := r.fakeUsers.users[id]
	synced.Name = r.name
	r.fakeUsers.users[id] = synced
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

// A link sends kipitid the account's profile, then its friendships: the sync, which writes kipitid's profile here,
// writes the account's own back, and kipitid holds the visibility the account had here.
func TestLinkSendsProfile(t *testing.T) {
	ctx := context.Background()
	c, users, k := newLinkKipitid(t)
	me, _ := users.GetUserByEmail(ctx, "bo@example.com")
	me.Language, me.Unit, me.Visibility = "fr", domain.UnitLb, social.VisibilityPrivate
	users.users[me.ID] = me
	u, _, err := c.LinkOIDC(ctx, bo, pw)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(k.calls, []string{"profile " + me.ID, "linked " + me.ID}) {
		t.Errorf("calls = %v", k.calls)
	}
	if p := k.profiles[0]; *p.Name != "Bo" || *p.Language != "fr" || *p.Unit != domain.UnitLb || *p.Visibility != social.VisibilityPrivate {
		t.Errorf("sent %+v", p)
	}
	if u.LinkOwed || users.users[me.ID].LinkOwed {
		t.Errorf("still owed: %+v", users.users[me.ID])
	}
}

// The accounts linked before kipitfit knew kipitid send kipitid their profile and friendships once connected; one
// kipitid doesn't take stays owed.
func TestFinishLinks(t *testing.T) {
	ctx := context.Background()
	c, users, k := newKipitidService(t)
	ana, _ := users.CreateUser(ctx, domain.User{Email: "ana@b.c", Name: "Ana", Issuer: "https://id.example.com", Subject: "sub-ana",
		Visibility: social.VisibilityPrivate, LinkOwed: true})
	bo, _ := users.CreateUser(ctx, domain.User{Email: "bo@b.c", Name: "Bo", Issuer: "https://id.example.com", Subject: "sub-bo"})
	if err := c.FinishLinks(ctx); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(k.calls, []string{"profile " + ana.ID, "linked " + ana.ID}) || *k.profiles[0].Visibility != social.VisibilityPrivate {
		t.Errorf("calls = %v, %+v", k.calls, k.profiles)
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
// meanwhile (waiting to link, say) is signed out too.
func TestSignInOIDCAfterSignOut(t *testing.T) {
	ctx := context.Background()
	c, users, _ := newKipitidService(t)
	me, _, err := c.SignInOIDC(ctx, ana)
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
	again := ana
	again.AuthTime = time.Now().Add(-time.Second)
	if _, _, err := c.SignInOIDC(ctx, again); err != nil {
		t.Errorf("after = %v", err)
	}
	u.Banned = true
	users.users[me.ID] = u
	if _, _, err := c.SignInOIDC(ctx, again); !errors.Is(err, ErrSignInRevoked) {
		t.Errorf("banned = %v", err)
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
	if got := users.users[me.ID]; got.Subject != "" || got.PasswordHash == "" || len(k.calls) != 0 {
		t.Errorf("after: %+v, calls %v", got, k.calls)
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
