package users

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/kipit-labs/kipitid/social"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

var ctx = context.Background()

// fakeUsers is the store in memory; a nil method of the embedded repository panics, for what these tests don't use.
type fakeUsers struct {
	domain.AccountRepository
	users      map[string]domain.User
	identities map[string]bool
	left       []string
	deleted    []string
	err        error
	// readHook runs after GetUser read, as kipitid's sync running alongside would write.
	readHook func()
}

func newFake(us ...domain.User) *fakeUsers {
	f := &fakeUsers{users: map[string]domain.User{}, identities: map[string]bool{}}
	for _, u := range us {
		f.users[u.ID] = u
	}
	return f
}

func (f *fakeUsers) GetUser(_ context.Context, id string) (domain.User, error) {
	u, ok := f.users[id]
	if !ok {
		return u, domain.ErrNotFound
	}
	if f.readHook != nil {
		f.readHook()
	}
	return u, nil
}

func (f *fakeUsers) UpdateProfile(_ context.Context, u domain.User) error {
	f.users[u.ID] = u
	return nil
}

func (f *fakeUsers) UpdateSettings(_ context.Context, u domain.User) error {
	have := f.users[u.ID]
	have.Plates, have.PushMuted, have.SuggestOff = u.Plates, u.PushMuted, u.SuggestOff
	f.users[u.ID] = have
	return nil
}

func (f *fakeUsers) ChooseVisibility(_ context.Context, id string, v *social.Visibility) error {
	u := f.users[id]
	if v == nil {
		return domain.ErrNotFound // no sync yet
	}
	u.Visibility, u.VisibilityFrom = *v, domain.FromApp
	f.users[id] = u
	return nil
}

func (f *fakeUsers) ListIdentities(_ context.Context, id string) ([]accounts.ExternalIdentity, error) {
	if f.identities[id] {
		return []accounts.ExternalIdentity{{UserID: id, Subject: "sub-" + id}}, f.err
	}
	// Not linked, but known from before kipitfit left kipitid.
	return []accounts.ExternalIdentity{{UserID: id, Issuer: accounts.LeftIssuer("https://id.example.com"), Subject: "sub-" + id}}, f.err
}

func (f *fakeUsers) LeaveUser(_ context.Context, id string) error {
	f.left = append(f.left, id)
	return f.err
}

func (f *fakeUsers) DeleteUser(_ context.Context, id string) error {
	f.deleted = append(f.deleted, id)
	return nil
}

func user(id, name string) domain.User {
	return domain.User{Account: accounts.Account{ID: id, Email: id + "@example.com", Name: name}, Unit: domain.UnitKg,
		Visibility: social.VisibilityFriends}
}

func TestUpdateMe(t *testing.T) {
	users := newFake(user("ana", "Ana"))
	c := NewService(users, false)
	me := users.users["ana"]
	bad, long := "de", strings.Repeat("a", accounts.MaxName+1)
	unit, everyone := domain.Unit("st"), social.Visibility("everyone")
	for name, p := range map[string]Profile{"language": {Language: &bad}, "unit": {Unit: &unit}, "visibility": {Visibility: Choice{true, &everyone}},
		"no kipitid to follow": {Visibility: Choice{Set: true}},
		"name":                 {Name: &long}} {
		if _, err := c.UpdateMe(ctx, me, p); !domain.IsKind(err, domain.ErrInvalid) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	fr, lb, public, name := "fr", domain.UnitLb, social.VisibilityPublic, "  Ana B "
	u, err := c.UpdateMe(ctx, me, Profile{Name: &name, Language: &fr, Unit: &lb, Visibility: Choice{true, &public}})
	if err != nil || u.Language != "fr" || u.Unit != lb || u.Visibility != public || u.Name != "Ana B" || users.users["ana"].Name != "Ana B" {
		t.Fatalf("UpdateMe = %+v, %v", u, err)
	}

	// Plates come back heaviest first, once each; a set out of bounds is refused.
	u, err = c.UpdateMe(ctx, u, Profile{Plates: &domain.Plates{BarG: 15000, PlatesG: []int{2500, 20000, 2500, 10000}}})
	if err != nil || u.Plates == nil || u.Plates.BarG != 15000 || !slices.Equal(u.Plates.PlatesG, []int{20000, 10000, 2500}) {
		t.Fatalf("plates = %+v, %v", u.Plates, err)
	}
	for _, p := range []domain.Plates{{BarG: 20000}, {BarG: -1, PlatesG: []int{1000}}, {BarG: 20000, PlatesG: []int{0}}} {
		if _, err := c.UpdateMe(ctx, u, Profile{Plates: &p}); !domain.IsKind(err, domain.ErrPlates) {
			t.Errorf("plates %+v: %v", p, err)
		}
	}

	// Muted kinds are kept sorted, once each; an unknown kind is refused, an empty list turns all back on.
	muted := []domain.PushKind{domain.PushKudos, domain.PushComment, domain.PushKudos}
	if u, err = c.UpdateMe(ctx, u, Profile{PushMuted: &muted}); err != nil || !slices.Equal(u.PushMuted, []domain.PushKind{domain.PushComment, domain.PushKudos}) {
		t.Fatalf("muted = %v, %v", u.PushMuted, err)
	}
	if _, err := c.UpdateMe(ctx, u, Profile{PushMuted: &[]domain.PushKind{"spam"}}); !domain.IsKind(err, domain.ErrPushKind) {
		t.Errorf("unknown kind: %v", err)
	}
	if u, err = c.UpdateMe(ctx, u, Profile{PushMuted: &[]domain.PushKind{}}); err != nil || len(u.PushMuted) != 0 {
		t.Errorf("unmute all = %v, %v", u.PushMuted, err)
	}
}

// Connected to kipitid, a linked account's profile is kipitid's; its own settings stay here, saved over what the
// sync wrote meanwhile. An account made here, not linked, keeps its profile here.
func TestUpdateMeAtKipitid(t *testing.T) {
	users := newFake(user("ana", "Ana"), user("lo", "Lo"))
	users.identities["ana"] = true
	c := NewService(users, true)
	me := users.users["ana"]
	name, lang, unit, vis := "Ana B", "fr", domain.UnitLb, social.VisibilityPublic
	plates := domain.Plates{BarG: 20000, PlatesG: []int{10000, 20000}}
	for field, p := range map[string]Profile{
		"name": {Name: &name, Plates: &plates}, "language": {Language: &lang}, "unit": {Unit: &unit, Visibility: Choice{true, &vis}},
	} {
		if _, err := c.UpdateMe(ctx, me, p); !errors.Is(err, ErrProfileAtProvider) {
			t.Errorf("%s = %v", field, err)
		}
	}
	if saved := users.users["ana"]; saved.Name != "Ana" || saved.Plates != nil {
		t.Errorf("saved %+v", saved)
	}
	users.readHook = func() {
		synced := users.users["ana"]
		synced.Name = "Ana from trek"
		users.users["ana"] = synced
	}
	got, err := c.UpdateMe(ctx, me, Profile{Plates: &plates, SuggestOff: new(true)})
	if saved := users.users["ana"]; err != nil || got.Plates == nil || saved.Plates == nil || !saved.SuggestOff || saved.Name != "Ana from trek" {
		t.Errorf("plates = %+v, %v; saved %+v", got, err, saved)
	}
	users.readHook = nil
	// Who sees the workouts is chosen here, or kipitid's once a sync brought it.
	for body, want := range map[string]error{`{"visibility":"public"}`: nil, `{"visibility":null}`: domain.ErrVisibility,
		`{"visibility":"everyone"}`: domain.ErrVisibility, `{"unit":"lb","visibility":"private"}`: ErrProfileAtProvider} {
		var p Profile
		if err := json.Unmarshal([]byte(body), &p); err != nil {
			t.Fatal(err)
		}
		if _, err := c.UpdateMe(ctx, me, p); !errors.Is(err, want) {
			t.Errorf("%s: %v", body, err)
		}
	}
	if saved := users.users["ana"]; saved.Visibility != vis || saved.VisibilityFrom != domain.FromApp || saved.Name != "Ana from trek" {
		t.Errorf("chosen: %+v", saved)
	}
	if _, err := c.UpdateMe(ctx, users.users["lo"], Profile{Name: &name}); err != nil || users.users["lo"].Name != "Ana B" {
		t.Errorf("local = %v, %+v", err, users.users["lo"])
	}
	users.err = errors.New("db down")
	if _, err := c.UpdateMe(ctx, me, Profile{Plates: &plates}); !errors.Is(err, users.err) {
		t.Errorf("store down: %v", err)
	}
	if _, err := c.UpdateMe(ctx, user("gone", "Gone"), Profile{Plates: &plates}); err == nil {
		t.Error("a user gone meanwhile saved")
	}
}

// Connected, deleting an account goes through LeaveUser, which leaves kipitfit for one linked to kipitid (the store
// tells, in its transaction); else the account is deleted.
func TestRepoDeleteUser(t *testing.T) {
	users := newFake()
	for _, connected := range []bool{true, false} {
		if err := (Repo{AccountRepository: users, Connected: connected}).DeleteUser(ctx, "ana"); err != nil {
			t.Fatal(err)
		}
	}
	if !slices.Equal(users.left, []string{"ana"}) || !slices.Equal(users.deleted, []string{"ana"}) {
		t.Errorf("left %v, deleted %v", users.left, users.deleted)
	}
	users.err = errors.New("db down")
	if err := (Repo{AccountRepository: users, Connected: true}).DeleteUser(ctx, "ana"); !errors.Is(err, users.err) {
		t.Errorf("store down: %v", err)
	}
}
