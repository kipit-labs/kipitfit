package sqlite

import (
	"context"
	"testing"

	"github.com/kipit-labs/kipitid/accounts"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

// Mappings are per user, a later save overwrites a name, and they go with
// their exercise.
func TestImportMappings(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	a, _ := s.CreateUser(ctx, domain.User{Account: accounts.Account{Email: "a@b.c", PasswordHash: "h"}})
	b, _ := s.CreateUser(ctx, domain.User{Account: accounts.Account{Email: "b@b.c", PasswordHash: "h"}})
	if _, err := s.SyncLibrary(ctx, "v1", []domain.Exercise{libraryRow("bench", "Bench Press"), libraryRow("squat", "Squat")}); err != nil {
		t.Fatal(err)
	}
	lib, _ := s.ListExercises(ctx, a.ID)
	bench, squat := lib[0].ID, lib[1].ID
	carry, err := s.CreateExercise(ctx, domain.Exercise{OwnerID: a.ID, Name: "Carry", Kind: domain.KindDistanceDuration,
		Category: "strength", Equipment: "other", PrimaryMuscles: []string{"traps"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SaveImportMappings(ctx, a.ID, map[string]string{"Bench Press (Barbell)": squat, "Farmer Walk": carry.ID}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveImportMappings(ctx, a.ID, map[string]string{"Bench Press (Barbell)": bench}); err != nil {
		t.Fatal(err)
	}
	_ = s.SaveImportMappings(ctx, b.ID, map[string]string{"Bench Press (Barbell)": squat})
	if err := s.SaveImportMappings(ctx, b.ID, nil); err != nil {
		t.Fatal(err)
	}
	got, err := s.ImportMappings(ctx, a.ID)
	if err != nil || len(got) != 2 || got["Bench Press (Barbell)"] != bench || got["Farmer Walk"] != carry.ID {
		t.Fatalf("a's = %v, %v", got, err)
	}
	if got, _ := s.ImportMappings(ctx, b.ID); got["Bench Press (Barbell)"] != squat {
		t.Errorf("b's = %v", got)
	}
	if err := s.DeleteExercise(ctx, carry.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.ImportMappings(ctx, a.ID); len(got) != 1 {
		t.Errorf("after delete = %v", got)
	}
}
