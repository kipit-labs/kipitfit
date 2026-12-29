package sqlite

import (
	"context"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/accounts"
	"github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/social"

	"github.com/kipit-labs/kipitfit/internal/domain"
	"github.com/kipit-labs/kipitfit/internal/ids"
)

// A visibility per app (kipitid's README): nobody's workouts show to more people through the upgrade, a sync, a link or
// a leave unless they follow kipitid, or asked. Tried on every mix of the account's visibility, the workouts' own, the
// one of the person the sync had made and kipitid's.

var visibilities = []social.Visibility{social.VisibilityPrivate, social.VisibilityFriends, social.VisibilityPublic}

// orNone adds none: no person made by the sync, or a workout that follows its owner's.
var orNone = append([]social.Visibility{""}, visibilities...)

// scene is an account with a workout of each visibility, seen by a friend, a stranger and someone signed out.
type scene struct {
	account, subject  string
	viewers, workouts map[string]string
}

type trial struct {
	*testing.T
	s       *Store
	person  func(string, social.Visibility) string
	workout func(string, social.Visibility) string
}

func newTrial(t *testing.T, s *Store) trial { return trial{t, s, personOf(t, s), workoutOf(t, s)} }

func (r trial) must(err error) {
	r.Helper()
	if err != nil {
		r.Fatal(err)
	}
}

// scene makes an account showing at v and, unless stub is "", the person the sync made for its subject, a friend of the
// same friend.
func (r trial) scene(v, stub social.Visibility) scene {
	r.Helper()
	sc := scene{account: r.person("Ana", v), subject: ids.New(), workouts: map[string]string{}}
	friend := r.person("Bo", social.VisibilityPrivate)
	r.befriend(sc.account, friend)
	if stub != "" {
		r.sync(sc, stub)
		id, err := r.s.People(idp).UserID(context.Background(), sc.subject)
		r.must(err)
		r.befriend(friend, id)
	}
	r.dress(&sc, friend)
	return sc
}

func (r trial) dress(sc *scene, friend string) {
	r.Helper()
	sc.viewers = map[string]string{"friend": friend, "stranger": r.person("Cy", social.VisibilityPrivate), "nobody": ""}
	for _, own := range orNone {
		sc.workouts[fmt.Sprintf("workout %q", own)] = r.workout(sc.account, own)
	}
}

func (r trial) befriend(a, b string) {
	r.Helper()
	ctx := context.Background()
	r.must(r.s.CreateFriendship(ctx, social.Friendship{RequesterID: a, AddresseeID: b, CreatedAt: now()}))
	r.must(r.s.AcceptFriendship(ctx, a, b, now()))
}

func (r trial) sync(sc scene, v social.Visibility) {
	r.Helper()
	r.must(r.s.People(idp).UpsertUser(context.Background(), client.User{Subject: sc.subject, Name: "Ana", Visibility: v}))
}

func (r trial) choose(sc scene, v *social.Visibility) {
	r.Helper()
	r.must(r.s.ChooseVisibility(context.Background(), sc.account, v))
}

func (r trial) user(sc scene) domain.User {
	r.Helper()
	u, err := r.s.GetUser(context.Background(), sc.account)
	r.must(err)
	return u
}

// seen is every (viewer, workout) that shows, opened, in the account's history or in the feed.
func (r trial) seen(sc scene) map[string]bool {
	r.Helper()
	ctx, out := context.Background(), map[string]bool{}
	soc, owner := social.NewService(r.s, time.Now), r.user(sc)
	for who, viewer := range sc.viewers {
		rel, err := soc.Relation(ctx, viewer, sc.account)
		r.must(err)
		listed, err := r.s.ListWorkouts(ctx, sc.account, social.VisibleTo(rel), "", 100)
		r.must(err)
		var fed []domain.Workout
		if viewer != "" {
			fed, err = r.s.ListFeed(ctx, viewer, "", 100)
			r.must(err)
		}
		for name, id := range sc.workouts {
			w, err := r.s.FindWorkout(ctx, id)
			r.must(err)
			is := func(w domain.Workout) bool { return w.ID == id }
			if social.CanView(social.EffectiveVisibility(w.Visibility, owner.Visibility), rel) {
				out[who+" opens "+name] = true
			}
			if slices.ContainsFunc(listed, is) {
				out[who+" lists "+name] = true
			}
			if slices.ContainsFunc(fed, is) {
				out[who+" is fed "+name] = true
			}
		}
	}
	return out
}

func (r trial) noMore(what string, before, after map[string]bool) {
	r.Helper()
	for k := range after {
		if !before[k] {
			r.Fatalf("%s: %s, new", what, k)
		}
	}
}

func (r trial) same(what string, before, after map[string]bool) {
	r.Helper()
	if !maps.Equal(before, after) {
		r.Fatalf("%s: shows %v, was %v", what, after, before)
	}
}

func (r trial) link(sc scene) {
	r.Helper()
	r.must(r.s.HandOver(context.Background(), accounts.ExternalIdentity{UserID: sc.account, Issuer: idp, Subject: sc.subject}))
	// As the accounts module: signs in at kipitid only from now on, so coming back there brings the link back.
	r.must(r.s.UpdatePassword(context.Background(), sc.account, ""))
}

// A link, its first sync, leaving kipitid and coming back, choices made here, then leaving kipitfit.
func TestVisibilityNeverWidens(t *testing.T) {
	ctx := context.Background()
	r := newTrial(t, newStore(t))
	admin := linked(t, r.s, "admin@b.c", "Admin", "sub-admin")
	for _, own := range visibilities {
		for _, stub := range orNone {
			for _, v := range visibilities {
				name := fmt.Sprintf("account %s, person %q, kipitid %s", own, stub, v)
				sc := r.scene(own, stub)
				before := r.seen(sc)
				r.link(sc)
				r.same(name+": link", before, r.seen(sc))
				if u := r.user(sc); u.KipitidVisibility != "" {
					t.Fatalf("%s: linked with kipitid's %s", name, u.KipitidVisibility)
				}
				r.must(r.s.SettleLink(ctx, sc.account))
				r.noMore(name+": link settled", before, r.seen(sc))
				// kipitid's change that came in no sync yet widens nothing for someone who doesn't follow it.
				follows := stub != "" && own == stub
				r.sync(sc, v)
				synced := r.seen(sc)
				if !follows {
					r.noMore(name+": sync", before, synced)
				}

				r.must(r.s.Leave(ctx, idp, admin.ID))
				r.same(name+": leave kipitid", synced, r.seen(sc))
				u := r.user(sc)
				u.Visibility = social.VisibilityPrivate // on the settings page, without kipitid
				r.must(r.s.UpdateProfile(ctx, u))
				narrowed := r.seen(sc)
				r.must(r.s.Rejoin(ctx, idp))
				r.same(name+": back at kipitid", narrowed, r.seen(sc))
				r.sync(sc, v)
				r.noMore(name+": sync once back", narrowed, r.seen(sc))

				for _, chosen := range visibilities {
					r.choose(sc, &chosen)
					want := r.seen(sc)
					for _, w := range visibilities {
						r.sync(sc, w)
						r.same(fmt.Sprintf("%s, chose %s, then %s", name, chosen, w), want, r.seen(sc))
					}
				}
				chosen := r.seen(sc)
				r.must(r.s.Leave(ctx, idp, admin.ID))
				if err := r.s.ChooseVisibility(ctx, sc.account, nil); !domain.IsKind(err, domain.ErrNotFound) {
					t.Fatalf("%s: follows no kipitid: %v", name, err)
				}
				r.must(r.s.Rejoin(ctx, idp))
				r.sync(sc, social.VisibilityFriends)
				r.same(name+": chose, left, back", chosen, r.seen(sc))

				r.choose(sc, nil)
				if u := r.user(sc); u.Visibility != social.VisibilityFriends || u.VisibilityFrom != domain.FromKipitid {
					t.Fatalf("%s: follows kipitid at friends: %+v", name, u)
				}
				r.sync(sc, v)
				if u := r.user(sc); u.Visibility != v {
					t.Fatalf("%s: followed: %+v", name, u)
				}
				// Whoever leaves kipitfit is kipitid's person again.
				r.choose(sc, &visibilities[2])
				r.must(r.s.LeaveUser(ctx, sc.account))
				if u := r.user(sc); u.Visibility != v || u.KipitidVisibility != v || u.VisibilityFrom != domain.FromKipitid {
					t.Fatalf("%s: left as %+v", name, u)
				}
			}
		}
	}
}

// Whose choice holds after a link, for every pair of kipitid's: an account that kept its own only gets stricter, one
// that agreed with kipitid follows it, and one picked here before the first sync holds.
func TestVisibilityFrom(t *testing.T) {
	ctx := context.Background()
	r := newTrial(t, newStore(t))
	for _, own := range visibilities {
		for _, stub := range orNone {
			for _, picked := range []bool{false, true} {
				for _, first := range visibilities {
					for _, second := range visibilities {
						sc := r.scene(own, stub)
						r.link(sc)
						if picked {
							r.choose(sc, &own)
						}
						says := []social.Visibility{first, second}
						if stub != "" {
							says = append([]social.Visibility{stub}, says...) // the settled link's
						}
						want, from := own, domain.FromLink
						if picked {
							from = domain.FromApp
						} else if own == says[0] {
							from = domain.FromKipitid
						}
						for i, v := range says {
							if i == 0 && stub != "" {
								r.must(r.s.SettleLink(ctx, sc.account))
							} else {
								r.sync(sc, v)
							}
							if from == domain.FromKipitid || from == domain.FromLink && slices.Index(visibilities, v) < slices.Index(visibilities, want) {
								want = v
							}
							if u := r.user(sc); u.Visibility != want || u.VisibilityFrom != from || u.KipitidVisibility != v {
								t.Fatalf("account %s (picked %v), kipitid %v, at %d: %s from %s, kipitid's %s; want %s from %s", own, picked, says, i,
									u.Visibility, u.VisibilityFrom, u.KipitidVisibility, want, from)
							}
						}
					}
				}
			}
		}
	}
}

// A sync between the link and its settling is newer than what the person had.
func TestSettleLinkKeepsTheSync(t *testing.T) {
	r := newTrial(t, newStore(t))
	sc := r.scene(social.VisibilityPublic, social.VisibilityPrivate)
	r.link(sc)
	r.sync(sc, social.VisibilityFriends)
	r.must(r.s.SettleLink(context.Background(), sc.account))
	if u := r.user(sc); u.Visibility != social.VisibilityFriends || u.KipitidVisibility != social.VisibilityFriends || u.LinkOwed {
		t.Errorf("settled: %+v", u)
	}
	if err := r.s.SettleLink(context.Background(), "nobody"); !domain.IsKind(err, domain.ErrNotFound) {
		t.Errorf("no one: %v", err)
	}
}

// An account made by a provider that wasn't kipitid yet owes it a link: what it showed since is its own.
func TestOwedAccountKeepsItsVisibility(t *testing.T) {
	r := newTrial(t, newStore(t))
	sc := scene{subject: "sub-ana"}
	u, err := r.s.CreateExternalUser(context.Background(), domain.User{Account: accounts.Account{Email: "ana@b.c", Name: "Ana", LinkOwed: true}},
		accounts.ExternalIdentity{Issuer: idp, Subject: sc.subject})
	r.must(err)
	sc.account = u.ID
	r.sync(sc, social.VisibilityPublic)
	if u := r.user(sc); u.Visibility != social.VisibilityFriends || u.VisibilityFrom != domain.FromLink {
		t.Errorf("synced: %+v", u)
	}
}

// Undone, a link leaves the visibility as it is and forgets kipitid's.
func TestUnlinkForgetsKipitidVisibility(t *testing.T) {
	ctx := context.Background()
	r := newTrial(t, newStore(t))
	sc := r.scene(social.VisibilityFriends, "")
	r.link(sc)
	r.sync(sc, social.VisibilityFriends)
	r.must(r.s.UpdatePassword(ctx, sc.account, "h")) // another way in, or it can't be undone
	is, err := r.s.ListIdentities(ctx, sc.account)
	r.must(err)
	_, err = r.s.UnlinkIdentity(ctx, sc.account, is[0].ID)
	r.must(err)
	if u := r.user(sc); u.Visibility != social.VisibilityFriends || u.KipitidVisibility != "" {
		t.Errorf("unlinked: %+v", u)
	}
	_, err = r.s.LinkOwedIdentity(ctx, accounts.ExternalIdentity{UserID: sc.account, Issuer: idp, Subject: sc.subject})
	r.must(err)
	r.sync(sc, social.VisibilityPublic)
	if u := r.user(sc); u.Visibility != social.VisibilityFriends || u.VisibilityFrom != domain.FromLink {
		t.Errorf("linked again: %+v", u)
	}
}

// The upgrade changes no visibility: whoever a sync reached follows kipitid, everyone else waits for their first.
func TestMigrateVisibility(t *testing.T) {
	ctx := context.Background()
	for _, synced := range []bool{true, false} {
		path := filepath.Join(t.TempDir(), "k.db")
		db := openBefore(t, path, "00026")
		exec := func(q string, args ...any) {
			t.Helper()
			if _, err := db.ExecContext(ctx, q, args...); err != nil {
				t.Fatal(err)
			}
		}
		if synced {
			exec("INSERT INTO settings (key, value) VALUES ('kipitid_cursor', '{}')")
		}
		type kase struct {
			how string
			v   social.Visibility
		}
		cases := map[string]kase{}
		for _, v := range visibilities {
			for _, how := range []string{"synced", "owed", "left", "local", "person"} {
				id := how + "-" + string(v)
				cases[id] = kase{how, v}
				var email any = id + "@b.c"
				if how == "person" {
					email = nil
				}
				exec("INSERT INTO users (id, email, password_hash, created_at, visibility, link_owed) VALUES (?, ?, '', '2026-11-01', ?, ?)", id, email, v, how == "owed")
				if how != "local" {
					issuer := idp
					if how == "left" {
						issuer = accounts.LeftIssuer(idp)
					}
					exec("INSERT INTO identities (id, user_id, issuer, subject, created_at) VALUES (?, ?, ?, ?, '2026-11-01')", id, id, issuer, "sub-"+id)
				}
			}
		}
		_ = db.Close()
		s, err := Open(ctx, path)
		if err != nil {
			t.Fatal(err)
		}
		r := newTrial(t, s)
		for id, c := range cases {
			follows := synced && (c.how == "synced" || c.how == "person")
			sc := scene{account: id, subject: "sub-" + id, workouts: map[string]string{}}
			want := domain.User{Visibility: c.v, VisibilityFrom: domain.FromKipitid}
			if follows {
				want.KipitidVisibility = c.v
			}
			if u := r.user(sc); u.Visibility != want.Visibility || u.VisibilityFrom != want.VisibilityFrom || u.KipitidVisibility != want.KipitidVisibility {
				t.Errorf("synced %v, %s: %+v", synced, id, u)
			}
			if c.how == "left" || c.how == "local" {
				continue
			}
			friend := r.person("Bo", social.VisibilityPrivate)
			r.befriend(id, friend)
			r.dress(&sc, friend)
			before := r.seen(sc)
			for _, v := range visibilities {
				r.sync(sc, v)
				if u := r.user(sc); follows && u.Visibility != v {
					t.Errorf("synced %v, %s follows %s: %+v", synced, id, v, u)
				}
				if !follows && c.v != social.VisibilityPrivate { // private agrees with the first sync: it follows from then on
					r.noMore(fmt.Sprintf("synced %v, %s, then %s", synced, id, v), before, r.seen(sc))
				}
			}
		}
		_ = s.Close()
	}
}
