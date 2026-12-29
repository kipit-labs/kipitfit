package programs

import (
	"context"
	"errors"
	"testing"

	"github.com/kipit-labs/kipitid/accounts"

	"github.com/kipit-labs/kipitfit/internal/domain"
	"github.com/kipit-labs/kipitfit/internal/usecase/routines"
)

type fakeRoutines struct{ domain.RoutineRepository }

// GetRoutine: "push" and "pull" are me's.
func (fakeRoutines) GetRoutine(_ context.Context, userID, id string) (domain.Routine, error) {
	if userID != "me" || (id != "push" && id != "pull") {
		return domain.Routine{}, domain.ErrNotFound
	}
	return domain.Routine{ID: id}, nil
}

// fakePrograms keeps the program last written.
type fakePrograms struct {
	domain.ProgramRepository
	saved domain.Program
}

func (f *fakePrograms) CreateProgram(_ context.Context, p domain.Program) (domain.Program, error) {
	f.saved = p
	return p, nil
}

func (f *fakePrograms) UpdateProgram(_ context.Context, p domain.Program) (domain.Program, error) {
	f.saved = p
	return p, nil
}

func TestPrograms(t *testing.T) {
	ctx := context.Background()
	repo := &fakePrograms{}
	c := NewService(repo, routines.NewService(fakeRoutines{}, nil, nil))
	me := domain.User{Account: accounts.Account{ID: "me"}}

	p, err := c.Create(ctx, me, Input{Name: "  Push  pull ", Weeks: 8, Routines: []string{"push", "pull", "push"}})
	if err != nil || p.Name != "Push pull" || p.UserID != "me" || p.Weeks != 8 || len(p.Days) != 3 || p.Days[2] != (domain.ProgramDay{Day: 2, RoutineID: "push"}) {
		t.Fatalf("created %+v, %v", p, err)
	}
	if _, err := c.Update(ctx, me, "p1", Input{Name: "Short", Weeks: 1, Routines: []string{"pull"}}); err != nil || repo.saved.ID != "p1" || repo.saved.Weeks != 1 {
		t.Errorf("updated %+v, %v", repo.saved, err)
	}

	one := []string{"push"}
	for name, bad := range map[string]struct {
		in   Input
		want error
	}{
		"no name":            {Input{Weeks: 1, Routines: one}, domain.ErrTitle},
		"no weeks":           {Input{Name: "P", Routines: one}, ErrWeeks},
		"too long":           {Input{Name: "P", Weeks: domain.MaxProgramWeeks + 1, Routines: one}, ErrWeeks},
		"no routine":         {Input{Name: "P", Weeks: 1}, ErrDays},
		"too many":           {Input{Name: "P", Weeks: 1, Routines: make([]string, domain.MaxProgramDays+1)}, ErrDays},
		"a routine not mine": {Input{Name: "P", Weeks: 1, Routines: []string{"push", "theirs"}}, domain.ErrNotFound},
	} {
		if _, err := c.Create(ctx, me, bad.in); !errors.Is(err, bad.want) {
			t.Errorf("create, %s: %v", name, err)
		}
		if _, err := c.Update(ctx, me, "p1", bad.in); !errors.Is(err, bad.want) {
			t.Errorf("update, %s: %v", name, err)
		}
	}
}
