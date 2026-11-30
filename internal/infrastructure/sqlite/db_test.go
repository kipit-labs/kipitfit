package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/fstest"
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
	if got, err := s.GetSession(ctx, "t"); err != nil || got.UserID != "a" {
		t.Errorf("session = %+v, %v", got, err)
	}
	if f, err := s.GetFriendship(ctx, "a", "b"); err != nil || f.RequesterID != "a" {
		t.Errorf("friendship = %+v, %v", f, err)
	}
	if _, err := s.db.ExecContext(ctx, "INSERT INTO users (id, password_hash, created_at) VALUES ('c', '', '2026-11-01'), ('d', '', '2026-11-01')"); err != nil {
		t.Errorf("users with no email: %v", err)
	}
	// Linked before kipitfit knew kipitid: it owes kipitid its profile and friendships.
	if owed, err := s.OwedLinks(ctx, "https://id.example.com"); err != nil || len(owed) != 1 || owed[0].ID != "l" {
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
		owed, err := s.OwedLinks(ctx, "https://id.example.com")
		var got []string
		for _, u := range owed {
			got = append(got, u.ID)
		}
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
