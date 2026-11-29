package sqlite

import (
	"context"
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

// Making users.email NULL-able rebuilds the table: the rows pointing at users stay.
func TestMigratePeopleKeepsRows(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "k.db")
	before := fstest.MapFS{}
	entries, _ := fs.ReadDir(migrations, "migrations")
	for _, e := range entries {
		if e.Name() < "00017" {
			b, _ := fs.ReadFile(migrations, "migrations/"+e.Name())
			before[e.Name()] = &fstest.MapFile{Data: b}
		}
	}
	db, err := openDB(ctx, path, before)
	if err != nil {
		t.Fatal(err)
	}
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
