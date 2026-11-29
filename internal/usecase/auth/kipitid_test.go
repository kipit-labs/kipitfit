package auth

import (
	"context"
	"errors"
	"testing"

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

// kipitid not taking the account's friendships fails the link, which keeps the account as it was: linking again
// works.
func TestLinkFailsAtKipitid(t *testing.T) {
	ctx := context.Background()
	c, users, k := newLinkKipitid(t)
	me, _ := users.GetUserByEmail(ctx, "bo@example.com")
	k.err = errors.New("down")
	if _, _, err := c.LinkOIDC(ctx, bo, pw); !errors.Is(err, domain.ErrKipitid) {
		t.Fatalf("link = %v", err)
	}
	if got := users.users[me.ID]; got.Subject != "" || got.PasswordHash == "" {
		t.Errorf("after the failed link: %+v", got)
	}
	k.err = nil
	if u, _, err := c.LinkOIDC(ctx, bo, pw); err != nil || u.Subject != bo.Subject || users.users[me.ID].PasswordHash != "" {
		t.Errorf("again = %+v, %v", u, err)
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
