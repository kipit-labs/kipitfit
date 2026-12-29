package sqlite

import (
	"context"
	"testing"

	"github.com/kipit-labs/kipitid/accounts"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

func TestExerciseSteps(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	a, _ := s.CreateUser(ctx, domain.User{Account: accounts.Account{Email: "a@b.c", PasswordHash: "h"}})
	b, _ := s.CreateUser(ctx, domain.User{Account: accounts.Account{Email: "b@b.c", PasswordHash: "h"}})
	if _, err := s.SyncLibrary(ctx, "v1", []domain.Exercise{libraryRow("bench", "Bench"), libraryRow("row", "Row")}); err != nil {
		t.Fatal(err)
	}
	lib, _ := s.ListExercises(ctx, a.ID)
	bench, row := lib[0].ID, lib[1].ID
	for _, g := range []int{1000, 1250} { // set, then changed
		if err := s.SetExerciseStep(ctx, a.ID, bench, &g); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.SetExerciseStep(ctx, b.ID, row, ptr(5000)); err != nil {
		t.Fatal(err)
	}
	if got, err := s.ExerciseSteps(ctx, a.ID); err != nil || len(got) != 1 || got[bench] != 1250 {
		t.Fatalf("steps = %v, %v", got, err)
	}

	// A pack takes the library over: the step follows its exercise, unless the new one has its own already.
	if _, err := s.ReplaceLibrary(ctx, domain.Pack{Name: "t", Version: "1"}, []domain.Exercise{libraryRow("t:bench", "Bench")}, map[string]string{"bench": "t:bench"}); err != nil {
		t.Fatal(err)
	}
	lib, _ = s.ListExercises(ctx, a.ID)
	if got, _ := s.ExerciseSteps(ctx, a.ID); len(got) != 1 || got[lib[0].ID] != 1250 {
		t.Fatalf("steps after a pack = %v", got)
	}
	if err := s.SetExerciseStep(ctx, a.ID, bench, ptr(9000)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ReplaceLibrary(ctx, domain.Pack{Name: "t", Version: "2"}, []domain.Exercise{libraryRow("t:bench", "Bench")}, map[string]string{"bench": "t:bench"}); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.ExerciseSteps(ctx, a.ID); got[lib[0].ID] != 1250 {
		t.Errorf("steps after a second import = %v", got)
	}

	if err := s.SetExerciseStep(ctx, a.ID, lib[0].ID, nil); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteUser(ctx, b.ID); err != nil {
		t.Fatal(err)
	}
	if n, err := s.db.NewSelect().Model((*exerciseStepRow)(nil)).Where("exercise_id != ?", bench).Count(ctx); err != nil || n != 0 {
		t.Errorf("steps left = %d, %v", n, err)
	}
}
