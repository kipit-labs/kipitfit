package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/accounts"

	"github.com/kipit-labs/kipitfit/internal/domain"
	"github.com/kipit-labs/kipitfit/internal/ids"
)

func TestPrograms(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	a, _ := s.CreateUser(ctx, domain.User{Account: accounts.Account{Email: "a@b.c", PasswordHash: "h"}})
	b, _ := s.CreateUser(ctx, domain.User{Account: accounts.Account{Email: "b@b.c", PasswordHash: "h"}})
	routine := func(name string) string {
		r, err := s.CreateRoutine(ctx, domain.Routine{UserID: a.ID, Name: name})
		if err != nil {
			t.Fatal(err)
		}
		return r.ID
	}
	push, pull, legs := routine("Push"), routine("Pull"), routine("Legs")
	days := func(ids ...string) (out []domain.ProgramDay) {
		for _, id := range ids {
			out = append(out, domain.ProgramDay{RoutineID: id})
		}
		return out
	}
	p, err := s.CreateProgram(ctx, domain.Program{UserID: a.ID, Name: "PPL", Weeks: 4, Days: days(push, pull, legs)})
	if err != nil || len(p.Days) != 3 || p.Days[2] != (domain.ProgramDay{Day: 2, RoutineID: legs}) || p.StartedAt != nil || p.Last != nil {
		t.Fatalf("created %+v, %v", p, err)
	}
	other, _ := s.CreateProgram(ctx, domain.Program{UserID: a.ID, Name: "Other", Weeks: 1, Days: days(push)})

	get := func(id string) domain.Program {
		t.Helper()
		ps, err := s.ListPrograms(ctx, a.ID)
		if err != nil || len(ps) != 2 || ps[0].ID != p.ID {
			t.Fatalf("programs = %+v, %v", ps, err)
		}
		if id == p.ID {
			return ps[0]
		}
		return ps[1]
	}
	// One followed at a time.
	for _, id := range []string{other.ID, p.ID} {
		if err := s.StartProgram(ctx, a.ID, id); err != nil {
			t.Fatal(err)
		}
	}
	if get(p.ID).StartedAt == nil || get(other.ID).StartedAt != nil {
		t.Errorf("followed: %+v, %+v", get(p.ID), get(other.ID))
	}

	start := time.Date(2026, 11, 20, 18, 0, 0, 0, time.UTC)
	train := func(id string, week, day int) {
		t.Helper()
		if _, err := s.PutWorkout(ctx, domain.Workout{ID: id, UserID: a.ID, Title: "W", StartedAt: start, EndedAt: start.Add(time.Hour),
			Program: &domain.ProgramRef{ID: p.ID, Week: week, Day: day}}); err != nil {
			t.Fatal(err)
		}
	}
	at := func(week, day int) {
		t.Helper()
		if l := get(p.ID).Last; l == nil || l.Week != week || l.Day != day || !l.DoneAt.Equal(start.Add(time.Hour)) {
			t.Fatalf("last = %+v, want week %d day %d", l, week, day)
		}
	}
	first, second := ids.New(), ids.New()
	train(first, 0, 2)
	train(second, 1, 0)
	train(second, 1, 0)    // sent again
	train(second, 1, 1)    // already a day
	train(ids.New(), 1, 0) // a day already done, from another phone
	at(1, 0)
	// An edit says nothing of a program: it stays the day it was.
	if _, err := s.PutWorkout(ctx, domain.Workout{ID: second, UserID: a.ID, Title: "Renamed", StartedAt: start, EndedAt: start.Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	at(1, 0)

	// A program that isn't theirs, or is gone, keeps no workout from being saved.
	if w, err := s.PutWorkout(ctx, domain.Workout{ID: ids.New(), UserID: b.ID, Title: "W", StartedAt: start, EndedAt: start,
		Program: &domain.ProgramRef{ID: p.ID, Week: 2}}); err != nil || w.ID == "" {
		t.Errorf("b's workout = %+v, %v", w, err)
	}
	at(1, 0)

	// Changed or losing a routine, it stays where it is at, and the days left keep their place.
	if got, err := s.UpdateProgram(ctx, domain.Program{ID: p.ID, UserID: a.ID, Name: "PPL 2", Weeks: 6, Days: days(push, pull, legs, push)}); err != nil ||
		got.Name != "PPL 2" || got.Weeks != 6 || len(got.Days) != 4 || got.StartedAt == nil || got.Last == nil {
		t.Errorf("updated %+v, %v", got, err)
	}
	if err := s.DeleteRoutine(ctx, a.ID, pull); err != nil {
		t.Fatal(err)
	}
	if got := get(p.ID).Days; len(got) != 3 || got[1] != (domain.ProgramDay{Day: 2, RoutineID: legs}) {
		t.Errorf("days without the routine = %+v", got)
	}
	// Deleting the last workout takes it a step back.
	if err := s.DeleteWorkout(ctx, a.ID, second); err != nil {
		t.Fatal(err)
	}
	at(0, 2)

	for name, err := range map[string]error{
		"update": func() error {
			_, err := s.UpdateProgram(ctx, domain.Program{ID: p.ID, UserID: b.ID, Name: "x", Weeks: 1, Days: days(push)})
			return err
		}(),
		"start": s.StartProgram(ctx, b.ID, p.ID), "stop": s.StopProgram(ctx, b.ID, p.ID), "delete": s.DeleteProgram(ctx, b.ID, p.ID),
	} {
		if !domain.IsKind(err, domain.ErrNotFound) {
			t.Errorf("b's %s of a's program: %v", name, err)
		}
	}
	// Stopped, then started again from its first day; the workouts stay.
	if err := s.StopProgram(ctx, a.ID, p.ID); err != nil || get(p.ID).StartedAt != nil {
		t.Errorf("stop: %v", err)
	}
	if err := s.StartProgram(ctx, a.ID, p.ID); err != nil || get(p.ID).Last != nil {
		t.Errorf("start again: %v", err)
	}
	if err := s.DeleteProgram(ctx, a.ID, p.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetWorkout(ctx, a.ID, first); err != nil {
		t.Errorf("the program took a workout with it: %v", err)
	}
}
