package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/pressly/goose/v3"
)

func TestPrunePreMigrate(t *testing.T) {
	path := filepath.Join(t.TempDir(), "k.db")
	for _, v := range []int{2, 9, 10, 11, 12} {
		if err := os.WriteFile(fmt.Sprintf("%s.pre-migrate-%d", path, v), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	prunePreMigrate(path)
	left, _ := filepath.Glob(path + ".pre-migrate-*")
	slices.Sort(left)
	want := []string{path + ".pre-migrate-10", path + ".pre-migrate-11", path + ".pre-migrate-12"}
	if !slices.Equal(left, want) {
		t.Errorf("left %v, want %v", left, want)
	}
}

// openBefore opens a database at path migrated up to the migration named first, not included.
func openBefore(t *testing.T, path, first string) *sql.DB {
	t.Helper()
	before := fstest.MapFS{}
	entries, _ := fs.ReadDir(migrations, "migrations")
	for _, e := range entries {
		if e.Name() < first {
			b, _ := fs.ReadFile(migrations, "migrations/"+e.Name())
			before[e.Name()] = &fstest.MapFile{Data: b}
		}
	}
	db, err := openDB(context.Background(), path, before)
	if err != nil {
		t.Fatal(err)
	}
	return db
}

// Making users.email NULL-able rebuilds the table: the rows pointing at users stay.
func TestMigratePeopleKeepsRows(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "k.db")
	db := openBefore(t, path, "00017")
	for _, q := range []string{
		"INSERT INTO users (id, email, password_hash, created_at) VALUES ('a', 'a@b.c', 'h', '2026-11-01'), ('b', 'b@b.c', 'h', '2026-11-01')",
		"INSERT INTO users (id, email, password_hash, created_at, issuer, subject) VALUES ('l', 'l@b.c', '', '2026-11-01', 'https://id.example.com', 'sub-l')",
		"INSERT INTO sessions (token_hash, user_id, created_at, expires_at) VALUES ('t', 'a', '2026-11-01', '2099-01-01')",
		"INSERT INTO friendships (user_a, user_b, requested_by, created_at) VALUES ('a', 'b', 'a', '2026-11-01')",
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
	if f, err := s.GetFriendship(ctx, "a", "b"); err != nil || f.RequesterID != "a" {
		t.Errorf("friendship = %+v, %v", f, err)
	}
	if _, err := s.db.ExecContext(ctx, "INSERT INTO users (id, password_hash, created_at) VALUES ('c', '', '2026-11-01'), ('d', '', '2026-11-01')"); err != nil {
		t.Errorf("users with no email: %v", err)
	}
	// Linked before kipitfit knew kipitid: it owes kipitid its profile and friendships.
	if owed, err := s.OwedLinks(ctx); err != nil || !slices.Equal(owed, []string{"l"}) {
		t.Errorf("owed = %+v, %v", owed, err)
	}
	var fk int
	if err := s.db.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&fk); err != nil || fk != 1 {
		t.Errorf("foreign keys = %d, %v", fk, err)
	}
	if err := s.DeleteUser(ctx, "a"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetFriendship(ctx, "a", "b"); err == nil {
		t.Error("deleting a user still cascades")
	}
}

// The links kipitid hasn't settled when the upgrade lands would have sent it their profile: connected to kipitid,
// their workouts that follow the account's visibility keep it. Settled links, and a database kipitid's sync never
// wrote, stay as they were; there the accounts the provider made owe kipitid their profile, for its first snapshot.
func TestMigrateOwedWorkouts(t *testing.T) {
	ctx := context.Background()
	for _, connected := range []bool{true, false} {
		path := filepath.Join(t.TempDir(), "k.db")
		db := openBefore(t, path, "00020")
		qs := []string{
			"INSERT INTO users (id, email, password_hash, created_at, visibility, issuer, subject, kipitid_owed) VALUES " +
				"('owed', 'o@b.c', '', '2026-11-01', 'private', 'https://id.example.com', 'sub-o', 1), " +
				"('settled', 's@b.c', '', '2026-11-01', 'private', 'https://id.example.com', 'sub-s', 0), " +
				"('local', 'l@b.c', 'h', '2026-11-01', 'private', NULL, NULL, 0), " +
				"('person', NULL, '', '2026-11-01', 'friends', 'https://id.example.com', 'sub-p', 0)",
			"INSERT INTO workouts (id, user_id, title, started_at, ended_at, volume_g, created_at, updated_at, visibility) VALUES " +
				"('w1', 'owed', 'W', '2026-11-01', '2026-11-01', 0, '2026-11-01', '2026-11-01', NULL), " +
				"('w2', 'owed', 'W', '2026-11-01', '2026-11-01', 0, '2026-11-01', '2026-11-01', 'public'), " +
				"('w3', 'settled', 'W', '2026-11-01', '2026-11-01', 0, '2026-11-01', '2026-11-01', NULL)",
		}
		if connected {
			qs = append(qs, "INSERT INTO settings (key, value) VALUES ('kipitid_cursor', '{}')")
		}
		for _, q := range qs {
			if _, err := db.ExecContext(ctx, q); err != nil {
				t.Fatal(err)
			}
		}
		_ = db.Close()
		s, err := Open(ctx, path)
		if err != nil {
			t.Fatal(err)
		}
		want := map[string]string{"w1": "", "w2": "public", "w3": ""}
		if connected {
			want["w1"] = "private"
		}
		for id, v := range want {
			var got sql.NullString
			if err := s.db.QueryRowContext(ctx, "SELECT visibility FROM workouts WHERE id = ?", id).Scan(&got); err != nil || got.String != v {
				t.Errorf("connected %v, %s: %q, %v; want %q", connected, id, got.String, err, v)
			}
		}
		got, err := s.OwedLinks(ctx)
		wantOwed := []string{"owed"}
		if !connected { // "settled" is one the provider made before it was kipitid
			wantOwed = append(wantOwed, "settled")
		}
		if err != nil || !slices.Equal(got, wantOwed) {
			t.Errorf("connected %v, owed = %v, %v", connected, got, err)
		}
		_ = s.Close()
	}
}

// The move to the accounts module keeps accounts, passwords, admins, kipitid's links and what its sync wrote,
// passkeys, invites and reset links; sessions changed shape and go: everyone signs in again. Down and up again keeps
// them too.
func TestMigrateAccounts(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "k.db")
	db := openBefore(t, path, "00022")
	for _, q := range []string{
		"INSERT INTO users (id, email, password_hash, created_at, is_admin) VALUES ('admin', 'admin@b.c', 'hash', '2026-11-01', 1)",
		"INSERT INTO users (id, email, password_hash, created_at, issuer, subject, kipitid_owed, banned, sessions_revoked_at) VALUES " +
			"('linked', 'l@b.c', '', '2026-11-01', '" + idp + "', 'sub-l', 1, 1, '2026-11-02T00:00:00Z')",
		"INSERT INTO users (id, email, password_hash, created_at, issuer, subject) VALUES ('person', NULL, '', '2026-11-01', '" + idp + "', 'sub-p')",
		"INSERT INTO passkeys (id, user_id, name, credential_id, credential, created_at) VALUES " +
			`('pk', 'admin', 'Phone', 'cred', '{"flags":{"backupEligible":true}}', '2026-11-01'), ` +
			`('pk2', 'admin', 'Key', 'cred2', '{"flags":{"backupEligible":false}}', '2026-11-01')`,
		"INSERT INTO invites (id, token_hash, email, created_by, created_at, expires_at) VALUES ('inv', 'inv-hash', 'new@b.c', 'admin', '2026-11-01', '2099-01-01')",
		"INSERT INTO password_resets (token_hash, user_id, created_at, expires_at) VALUES ('reset-hash', 'admin', '2026-11-01', '2099-01-01')",
		"INSERT INTO sessions (token_hash, user_id, created_at, expires_at) VALUES ('t', 'admin', '2026-11-01', '2099-01-01')",
		"INSERT INTO workouts (id, user_id, title, started_at, ended_at, volume_g, created_at, updated_at) VALUES " +
			"('w', 'linked', 'Push', '2026-11-01', '2026-11-01', 0, '2026-11-01', '2026-11-01')",
		"INSERT INTO friendships (user_a, user_b, requested_by, created_at) VALUES ('admin', 'linked', 'admin', '2026-11-01')",
		"INSERT INTO push_subscriptions (id, user_id, name, endpoint, p256dh, auth, created_at) VALUES " +
			"('ps', 'admin', 'Phone', 'https://push.example/1', 'k', 'a', '2026-11-01')",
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
	// kept checks a workout, a friendship and a push subscription stayed their people's, at any version.
	kept := func(when string) {
		t.Helper()
		var w, f, ps string
		err := s.db.QueryRowContext(ctx, "SELECT (SELECT user_id FROM workouts WHERE id = 'w'), "+
			"(SELECT user_a || ' ' || user_b FROM friendships), (SELECT user_id FROM push_subscriptions WHERE id = 'ps')").Scan(&w, &f, &ps)
		if err != nil || w != "linked" || f != "admin linked" || ps != "admin" {
			t.Errorf("%s: workout %q, friendship %q, push subscription %q, %v", when, w, f, ps, err)
		}
	}
	check := func(when string) {
		t.Helper()
		admin, err := s.GetUser(ctx, "admin")
		if err != nil || !admin.IsAdmin() || admin.PasswordHash != "hash" || !admin.MFA {
			t.Errorf("%s: admin = %+v, %v", when, admin, err)
		}
		if i, err := s.GetIdentity(ctx, idp, "sub-l"); err != nil || i.UserID != "linked" {
			t.Errorf("%s: linked identity = %+v, %v", when, i, err)
		}
		if l, err := s.GetUser(ctx, "linked"); err != nil || !l.LinkOwed || !l.KipitidBanned || l.SessionsRevokedAt == nil {
			t.Errorf("%s: linked = %+v, %v", when, l, err)
		}
		if id, err := s.People(idp).UserID(ctx, "sub-p"); err != nil || id != "person" {
			t.Errorf("%s: person = %q, %v", when, id, err)
		}
		if n, _ := s.CountUsers(ctx); n != 2 {
			t.Errorf("%s: CountUsers = %d", when, n)
		}
		if inv, err := s.GetInvite(ctx, "inv-hash"); err != nil || inv.Email != "new@b.c" {
			t.Errorf("%s: invite = %+v, %v", when, inv, err)
		}
		if r, err := s.FindReset(ctx, "reset-hash"); err != nil || r.UserID != "admin" {
			t.Errorf("%s: reset = %+v, %v", when, r, err)
		}
		kept(when)
	}
	check("up")
	pks, err := s.ListPasskeys(ctx, "admin")
	synced := map[string]bool{}
	for _, p := range pks {
		synced[p.ID] = p.Synced
	}
	if err != nil || len(pks) != 2 || !synced["pk"] || synced["pk2"] {
		t.Errorf("passkeys = %+v, %v", pks, err)
	}
	var n int
	if err := s.db.QueryRowContext(ctx, "SELECT count(*) FROM sessions").Scan(&n); err != nil || n != 0 {
		t.Errorf("sessions = %d, %v", n, err)
	}

	sub, _ := fs.Sub(migrations, "migrations")
	p, err := goose.NewProvider(goose.DialectSQLite3, s.db.DB, sub)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.DownTo(ctx, 21); err != nil {
		t.Fatal(err)
	}
	var admin int
	if err := s.db.QueryRowContext(ctx, "SELECT is_admin FROM users WHERE id = 'admin'").Scan(&admin); err != nil || admin != 1 {
		t.Errorf("down: is_admin = %d, %v", admin, err)
	}
	for id, sub := range map[string]string{"linked": "sub-l", "person": "sub-p"} {
		var iss, got string
		if err := s.db.QueryRowContext(ctx, "SELECT issuer, subject FROM users WHERE id = ?", id).Scan(&iss, &got); err != nil || iss != idp || got != sub {
			t.Errorf("down: %s at %q as %q, %v", id, iss, got, err)
		}
	}
	kept("down")
	if _, err := p.Up(ctx); err != nil {
		t.Fatal(err)
	}
	check("down and up")
}

// Admins with a kipitid identity become kipitid's (by_provider), and the others stay kipitfit's own; with only
// kipitid's, the oldest stays own, so the last own admin rule has someone to keep. Down drops the marker alone.
func TestMigrateAdminsByProvider(t *testing.T) {
	ctx := context.Background()
	for name, tt := range map[string]struct {
		users []string       // admins but m, who isn't; k… and m are linked to kipitid
		want  map[string]int // by_provider of each admin
	}{
		"an own admin and kipitid's": {[]string{"own", "k", "m"}, map[string]int{"own": 0, "k": 1}},
		"kipitid's only":             {[]string{"k2", "k", "m"}, map[string]int{"k": 0, "k2": 1}},
	} {
		path := filepath.Join(t.TempDir(), "k.db")
		db := openBefore(t, path, "00023")
		for i, id := range tt.users { // the first made last
			if _, err := db.ExecContext(ctx, "INSERT INTO users (id, email, password_hash, created_at) VALUES (?, ?, '', ?)",
				id, id+"@b.c", fmt.Sprintf("2026-11-0%d", 9-i)); err != nil {
				t.Fatal(err)
			}
		}
		for _, q := range []string{
			"INSERT INTO user_groups (user_id, name) SELECT id, 'admin' FROM users WHERE id != 'm'",
			"INSERT INTO identities (id, user_id, issuer, subject, created_at) SELECT 'i-' || id, id, '" + idp + "', 'sub-' || id, created_at " +
				"FROM users WHERE id LIKE 'k%' OR id = 'm'",
		} {
			if _, err := db.ExecContext(ctx, q); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
		}
		_ = db.Close()
		s, err := Open(ctx, path)
		if err != nil {
			t.Fatal(err)
		}
		var rows []struct {
			UserID     string `bun:"user_id"`
			ByProvider int    `bun:"by_provider"`
		}
		if err := s.db.NewRaw("SELECT user_id, by_provider FROM user_groups WHERE name = 'admin'").Scan(ctx, &rows); err != nil {
			t.Fatal(err)
		}
		got := map[string]int{}
		for _, r := range rows {
			got[r.UserID] = r.ByProvider
		}
		if !maps.Equal(got, tt.want) {
			t.Errorf("%s: by_provider = %v, want %v", name, got, tt.want)
		}

		sub, _ := fs.Sub(migrations, "migrations")
		p, err := goose.NewProvider(goose.DialectSQLite3, s.db.DB, sub)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := p.Down(ctx); err != nil {
			t.Fatalf("%s: down: %v", name, err)
		}
		var n int
		if err := s.db.QueryRowContext(ctx, "SELECT count(*) FROM user_groups WHERE name = 'admin'").Scan(&n); err != nil || n != len(tt.want) {
			t.Errorf("%s: down: %d admins, %v", name, n, err)
		}
		_ = s.Close()
	}
}
