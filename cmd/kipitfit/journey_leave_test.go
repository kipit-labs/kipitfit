package main

// Leaving kipitid: kipitfit keeps its people and their training, runs without kipitid, and knows everyone again when it
// connects to it later.

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/accounts"
	kipitid "github.com/kipit-labs/kipitid/client"
	"github.com/kipit-labs/kipitid/client/clienttest"
	"github.com/kipit-labs/kipitid/social"

	"github.com/kipit-labs/kipitfit/internal/config"
	"github.com/kipit-labs/kipitfit/internal/ids"
	"github.com/kipit-labs/kipitfit/internal/infrastructure/sqlite"
)

// rows is every row of every table of the database at path, each as text, sorted.
func rows(t *testing.T, path string) map[string][]string {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	list := func(query string) []string {
		rs, err := db.QueryContext(t.Context(), query)
		if err != nil {
			t.Fatal(err)
		}
		defer rs.Close()
		cols, _ := rs.Columns()
		var out []string
		for rs.Next() {
			row, to, text := make([]any, len(cols)), make([]any, len(cols)), make([]string, len(cols))
			for i := range row {
				to[i] = &row[i]
			}
			if err := rs.Scan(to...); err != nil {
				t.Fatal(err)
			}
			for i, c := range cols {
				text[i] = fmt.Sprintf("%s=%v", c, row[i])
			}
			out = append(out, strings.Join(text, " "))
		}
		if err := rs.Err(); err != nil {
			t.Fatal(err)
		}
		return out
	}
	all := map[string][]string{}
	for _, r := range list("SELECT name FROM sqlite_schema WHERE type = 'table'") {
		name := strings.TrimPrefix(r, "name=")
		all[name] = list(`SELECT * FROM "` + name + `"`)
		slices.Sort(all[name])
	}
	return all
}

// differ are the tables whose rows aren't the same in a and b.
func differ(a, b map[string][]string) []string {
	var out []string
	for _, name := range slices.Sorted(maps.Keys(a)) {
		if !slices.Equal(a[name], b[name]) {
			out = append(out, name)
		}
	}
	return out
}

// edited is rs with each match of the pattern replaced, sorted.
func edited(rs []string, pattern, by string) []string {
	out := make([]string, len(rs))
	for i, r := range rs {
		out[i] = regexp.MustCompile(pattern).ReplaceAllString(r, by)
	}
	slices.Sort(out)
	return out
}

// leaving is a world kipitfit was used in for a while: its own admin and Fay from before kipitid, Fay linked since;
// Ana, kipitid's admin, Bo and Oz, its other admin, who signed in from kipitid; Cy and Di, who never did; Eve, banned
// there. They train, are friends, and cheer each other on.
type leaving struct {
	*world
	path string
	ids  map[string]string // by subject
	hers string            // Ana's workout
}

func (l *leaving) asAdmin(subject string) *client {
	l.t.Helper()
	return l.signInFrom(&clienttest.User{Subject: subject, Groups: []string{"kipitfit:admin"}, AMR: []string{"pwd", "mfa"}})
}

// linkAt signs subject in at kipitid, where kipitfit asks for the password of their account, and links it. code passes the
// second factor of an account with one.
func (l *leaving) linkAt(subject, code string) *client {
	l.t.Helper()
	l.k.SignIn(&clienttest.User{Subject: subject, Email: subject + "@kipitfit.test", Name: subject})
	b := l.app.browser(l.t)
	if at := b.visit(kipitid.StartPath); at.String() != appURL+"/link-account" {
		l.t.Fatalf("%s landed on %s", subject, at)
	}
	linked := b.do("POST", kipitid.LinkPath, map[string]string{"password": password}, nil)
	if code == "" {
		want(l.t, "link "+subject, linked, http.StatusOK)
		return b
	}
	want(l.t, "link "+subject, linked, http.StatusAccepted)
	want(l.t, "their second factor", b.do("POST", "/api/auth/mfa", map[string]string{"code": code}, nil), http.StatusOK)
	return b
}

func newLeaving(t *testing.T) *leaving {
	t.Helper()
	path := filepath.Join(t.TempDir(), "kipitfit.db")
	st, err := sqlite.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	alone := serveStore(t, st, nil, func(*config.Config) {})
	alone.join(t, alone.setUp(t), "sub-fay@kipitfit.test", "Fay")

	k := clienttest.NewKipitid(t, "kipitfit", oidcSecret)
	l := &leaving{path: path, ids: map[string]string{}, hers: ids.New()}
	l.world = connectTo(t, k, alone.restarted(t, withOIDC(k.Provider, false)))
	people := map[string]string{"sub-ana": "Ana", "sub-bo": "Bo", "sub-oz": "Oz", "sub-cy": "Cy", "sub-di": "Di", "sub-eve": "Eve", "sub-fay": "Fay"}
	for subject, name := range people {
		l.person(subject, name)
	}
	l.pull()
	ana, bo := l.asAdmin("sub-ana"), l.signInAgain("sub-bo")
	eve := l.signInAgain("sub-eve")
	l.asAdmin("sub-oz")
	fay := l.linkAt("sub-fay", "")
	for pair, accepted := range map[[2]string]bool{{"sub-ana", "sub-bo"}: true, {"sub-cy", "sub-ana"}: true, {"sub-di", "sub-ana"}: false,
		{"sub-eve", "sub-bo"}: true, {"sub-fay", "sub-cy"}: true} {
		if err := k.Befriend(pair[0], pair[1], accepted); err != nil {
			t.Fatal(err)
		}
	}
	l.pull()
	squat := libraryExercise(t, ana, "Barbell Squat").ID
	at := time.Date(2026, 11, 20, 18, 0, 0, 0, time.UTC)
	finish(t, ana, l.hers, "", squat, at, set(100000, 5))
	for i, c := range []*client{bo, eve, fay} {
		finish(t, c, ids.New(), "", squat, at.AddDate(0, 0, i), set(60000, 8))
	}
	want(t, "kudos", bo.do("PUT", "/api/workouts/"+l.hers+"/kudos", nil, nil), http.StatusNoContent)
	want(t, "comment", bo.do("POST", "/api/workouts/"+l.hers+"/comments", map[string]string{"body": "Strong!"}, nil), http.StatusCreated)
	subscribe(t, bo, "https://web.push.apple.com/bo")
	k.SetUser(kipitid.User{Subject: "sub-eve", Name: "Eve", Unit: "kg", Visibility: social.VisibilityFriends, Banned: true})
	l.pull()
	for subject := range people {
		u, err := l.bySubject(subject)
		if err != nil {
			t.Fatal(err)
		}
		l.ids[subject] = u.ID
	}
	return l
}

// leave is the command, run beside the app on its own connection, with kipitid's address in the settings.
func (l *leaving) leave(email, issuer string) (string, error) {
	l.t.Helper()
	st, err := sqlite.Open(l.t.Context(), l.path)
	if err != nil {
		l.t.Fatal(err)
	}
	defer st.Close()
	var out bytes.Buffer
	err = leaveKipitid(l.t.Context(), config.Config{AppURL: appURL, OIDCIssuer: issuer}, st, email, &out, slog.New(slog.DiscardHandler))
	return out.String(), err
}

// choose opens link (or what the command printed) and sets the password, with an email for someone who has none.
func choose(t *testing.T, app *testApp, link, email string) *client {
	t.Helper()
	_, fragment, _ := strings.Cut(link, "/reset-password#")
	fragment, _, _ = strings.Cut(fragment, "\n")
	q, err := url.ParseQuery(fragment)
	if err != nil || q.Get("token") == "" || (q.Get("email") != "") != (email != "") {
		t.Fatalf("the link in %q: %v", link, err)
	}
	c := app.client(t)
	want(t, "choose a password", c.do("POST", "/api/auth/password/reset", map[string]string{"token": q.Get("token"), "password": password, "email": email}, nil),
		http.StatusOK)
	return c
}

// A leave refused or interrupted changes nothing, in any table.
func TestJourneyLeaveKipitidAllOrNothing(t *testing.T) {
	l := newLeaving(t)
	before := rows(t, l.path)
	for what, c := range map[string][2]string{
		"no one's email":            {"nobody@kipitfit.test", l.k.URL},
		"not an email":              {"sub-ana", l.k.URL},
		"someone banned at kipitid": {"sub-eve@kipitfit.test", l.k.URL},
		"another kipitid's address": {"sub-ana@kipitfit.test", "https://id.example.com"},
		"no address":                {"sub-ana@kipitfit.test", ""},
	} {
		if out, err := l.leave(c[0], c[1]); err == nil || out != "" {
			t.Errorf("%s: left, %q", what, out)
		}
	}
	db, err := sql.Open("sqlite", l.path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	// Its last write fails, all the others done.
	if _, err := db.ExecContext(t.Context(), `CREATE TRIGGER stop BEFORE UPDATE OF issuer ON identities BEGIN SELECT RAISE(ABORT, 'stopped'); END`); err != nil {
		t.Fatal(err)
	}
	if out, err := l.leave("sub-ana@kipitfit.test", l.k.URL); err == nil || !strings.Contains(err.Error(), "stopped") || out != "" {
		t.Errorf("interrupted: %q, %v", out, err)
	}
	if ts := differ(before, rows(t, l.path)); len(ts) != 0 {
		t.Errorf("a leave that failed changed %v", ts)
	}
	l.pull() // still connected
}

func TestJourneyLeaveKipitid(t *testing.T) {
	l := newLeaving(t)
	before := rows(t, l.path)
	out, err := l.leave("sub-ana@kipitfit.test", l.k.URL)
	if err != nil {
		t.Fatal(err)
	}
	after := rows(t, l.path)

	// Workouts, friendships, kudos and the rest: every row the same, but for how people sign in.
	if ts := differ(before, after); !slices.Equal(ts, []string{"audit_events", "identities", "password_resets", "sessions", "settings", "user_groups", "users"}) {
		t.Errorf("leaving changed %v", ts)
	}
	for _, name := range []string{"workouts", "friendships", "kudos", "comments", "push_subscriptions"} {
		if len(after[name]) == 0 {
			t.Errorf("no %s to keep", name)
		}
	}
	if got := edited(after["identities"], " issuer=left:", " issuer="); !slices.Equal(got, before["identities"]) {
		t.Errorf("identities = %v\nwere %v", got, before["identities"])
	}
	// And kipitid's picture, avatar id and visibility, forgotten.
	const ban = `avatar_id=\S*|kipitid_visibility=\S+|banned_at=\S.*? ban_reason=|kipitid_banned=\d`
	if got, was := edited(after["users"], ban, ""), edited(before["users"], ban, ""); !slices.Equal(got, was) {
		t.Errorf("users = %v\nwere %v", got, was)
	}
	if n := len(after["audit_events"]) - len(before["audit_events"]); n != 2 {
		t.Errorf("%d events in the audit log, want the leave and the link", n)
	}

	// A server still running brings no one back, and signs no one in at kipitid.
	l.person("sub-new", "New")
	if err := l.app.sync(context.Background()); err == nil || !strings.Contains(err.Error(), accounts.ErrLeftKipitid.Error()) {
		t.Errorf("synced after leaving: %v", err)
	}
	l.k.SignIn(&clienttest.User{Subject: "sub-bo", Email: "sub-bo@kipitfit.test"})
	b := l.app.browser(t)
	b.visit(kipitid.StartPath)
	want(t, "signed in at the kipitid left", b.do("GET", "/api/me", nil, nil), http.StatusUnauthorized)
	if ts := differ(after, rows(t, l.path)); len(ts) > 1 || len(ts) == 1 && ts[0] != "audit_events" {
		t.Errorf("a server still running changed %v", ts)
	}

	app := l.app.restarted(t, func(*config.Config) {})
	l.back(l.withoutKipitid(app, out))
}

// withoutKipitid lets the admin, then members, back in to the accounts they had. It returns a recovery code of Ana's.
func (l *leaving) withoutKipitid(app *testApp, out string) string {
	t := l.t
	ana := choose(t, app, out, "")
	if u := me(t, ana); u.ID != l.ids["sub-ana"] || !u.admin() {
		t.Fatalf("ana is %+v", u)
	}
	code := secondFactor(t, ana)
	var people []struct {
		ID, Name, Email string
		Pending         bool
		BannedAt        *time.Time
		Groups          []string
	}
	want(t, "members", ana.do("GET", "/api/admin/users", nil, &people), http.StatusOK)
	var pending []string
	for _, p := range people {
		if p.Pending {
			pending = append(pending, p.Name)
		}
		if (p.BannedAt != nil) != (p.Name == "Eve") || slices.Contains(p.Groups, "admin") != (p.Name == "Ana" || p.Name == "Admin") {
			t.Errorf("%+v", p)
		}
	}
	slices.Sort(pending)
	if len(people) != 8 || !slices.Equal(pending, []string{"Bo", "Cy", "Di", "Eve", "Fay", "Oz"}) {
		t.Fatalf("%d people, pending %v", len(people), pending)
	}
	passwordLink := func(subject string) string {
		var l2 struct{ Link string }
		want(t, "password link", ana.do("POST", "/api/admin/users/"+l.ids[subject]+"/password-link", map[string]string{}, &l2), http.StatusOK)
		return l2.Link
	}
	bo := choose(t, app, passwordLink("sub-bo"), "")
	if u := me(t, bo); u.ID != l.ids["sub-bo"] || len(connectionsOf(t, bo).Friends) != 2 {
		t.Errorf("bo is %+v, with %+v", u, connectionsOf(t, bo))
	}
	want(t, "ana's workout, to bo", bo.do("GET", "/api/workouts/"+l.hers, nil, nil), http.StatusOK)
	want(t, "bo's profile, his own now", bo.do("PATCH", "/api/me", map[string]any{"name": "Bobby"}, nil), http.StatusOK)
	cy := choose(t, app, passwordLink("sub-cy"), "sub-cy@kipitfit.test")
	if u := me(t, cy); u.ID != l.ids["sub-cy"] || u.Email != "sub-cy@kipitfit.test" || len(connectionsOf(t, cy).Friends) != 2 {
		t.Errorf("cy is %+v, with %+v", u, connectionsOf(t, cy))
	}
	want(t, "a link for someone banned", ana.do("POST", "/api/admin/users/"+l.ids["sub-eve"]+"/password-link", map[string]string{}, nil), http.StatusConflict, "banned_user")
	// Friends are kipitfit's own now.
	want(t, "ana accepts di", ana.do("PUT", "/api/social/friends/"+l.ids["sub-di"], nil, nil), http.StatusOK)
	want(t, "bo asks cy", bo.do("PUT", "/api/social/friends/"+l.ids["sub-cy"], nil, nil), http.StatusOK)

	// Run again with kipitid out of the settings, the command gives a new link.
	t.Setenv("KIPITFIT_DATA_DIR", filepath.Dir(l.path))
	t.Setenv("KIPITFIT_APP_URL", appURL)
	if err := leaveCmd([]string{"sub-ana@kipitfit.test"}); err != nil {
		t.Errorf("run again: %v", err)
	}
	want(t, "ana, still in", ana.do("GET", "/api/admin/users", nil, nil), http.StatusOK)
	return code
}

// back connects kipitfit to the kipitid it left: the same people, each once.
func (l *leaving) back(code string) {
	t := l.t
	l.world = connectTo(t, l.k, l.app.restarted(t, withOIDC(l.k.Provider, false)))
	l.pull()
	if u := me(t, l.signInAgain("sub-oz")); u.ID != l.ids["sub-oz"] || u.admin() {
		t.Errorf("oz is %+v", u)
	}
	if u := me(t, l.signInAgain("sub-fay")); u.ID != l.ids["sub-fay"] {
		t.Errorf("fay is %+v", u)
	}
	for subject, code := range map[string]string{"sub-ana": code, "sub-bo": "", "sub-cy": ""} {
		if u := me(t, l.linkAt(subject, code)); u.ID != l.ids[subject] || u.admin() != (subject == "sub-ana") {
			t.Errorf("%s is %+v", subject, u)
		}
	}
	for subject, id := range l.ids {
		if u, err := l.bySubject(subject); err != nil || u.ID != id {
			t.Errorf("%s is %s, %v, was %s", subject, u.ID, err, id)
		}
	}
	// kipitfit's own admin, the seven, and New, who came to kipitid since.
	if us := rows(t, l.path)["users"]; len(us) != 9 {
		t.Errorf("%d people: %v", len(us), us)
	}
	if ps := l.k.Friendships(); len(ps) != 6 {
		t.Errorf("kipitid's friendships, those made since too: %+v", ps)
	}
	if u, _ := l.bySubject("sub-bo"); u.Name != "Bo" {
		t.Errorf("bo's profile isn't kipitid's again: %+v", u)
	}
}

// A sign-in from kipitid waiting for its second factor when kipitfit leaves lets no one in after: Gil, linked
// without the link step (which removes it), still has his.
func TestJourneyLeaveKipitidMidSignIn(t *testing.T) {
	path := filepath.Join(t.TempDir(), "kipitfit.db")
	st, err := sqlite.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	alone := serveStore(t, st, nil, func(*config.Config) {})
	gil := alone.join(t, alone.setUp(t), "sub-gil@kipitfit.test", "Gil")
	code := secondFactor(t, gil)
	k := clienttest.NewKipitid(t, "kipitfit", oidcSecret)
	if err := linkOwed(st, me(t, gil).ID, k.URL, "sub-gil"); err != nil {
		t.Fatal(err)
	}
	k.SetUser(kipitid.User{Subject: "sub-gil", Name: "Gil", Unit: "kg", Visibility: social.VisibilityFriends})
	l := &leaving{path: path, world: connectTo(t, k, alone.restarted(t, withOIDC(k.Provider, false)))}
	l.signIn("sub-ana", "Ana")
	l.pull()
	k.SignIn(&clienttest.User{Subject: "sub-gil", Email: "sub-gil@kipitfit.test", Name: "Gil", Groups: []string{"kipitfit:admin"}})
	b := l.app.browser(t)
	b.visit(kipitid.StartPath)
	var state struct{ MFA []string }
	want(t, "state", b.do("GET", "/api/auth/state", nil, &state), http.StatusOK)
	if len(state.MFA) == 0 {
		t.Fatal("gil isn't asked for his second factor")
	}
	if _, err := l.leave("sub-ana@kipitfit.test", k.URL); err != nil {
		t.Fatal(err)
	}
	if r := b.do("POST", "/api/auth/mfa", map[string]string{"code": code}, nil); r.status < 400 {
		t.Errorf("the second factor, after leaving: %d %s", r.status, r)
	}
	want(t, "signed in from the kipitid left", b.do("GET", "/api/me", nil, nil), http.StatusUnauthorized)
	if u, err := st.GetUserByEmail(t.Context(), "sub-gil@kipitfit.test"); err != nil || u.IsAdmin() {
		t.Errorf("gil = %+v, %v", u, err)
	}
}

// The command says how it's used, and makes no database where there is none.
func TestLeaveCommand(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("KIPITFIT_DATA_DIR", dir)
	for _, args := range [][]string{nil, {"--help"}, {"a@b.c", "d@e.f"}, {"a@b.c"}} {
		if err := leaveCmd(args); err == nil {
			t.Errorf("%v: done", args)
		}
	}
	if fs, _ := filepath.Glob(dir + "/*"); len(fs) != 0 {
		t.Errorf("made %v", fs)
	}
}
