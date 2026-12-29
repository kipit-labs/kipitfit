package domain

import (
	"context"
	"time"
)

// Bounds of a program.
const (
	MaxProgramWeeks = 52
	MaxProgramDays  = 14
)

// Program is routines done in order, Weeks times over: by order, not by date, so a missed day only moves the rest.
type Program struct {
	ID     string       `json:"id"`
	UserID string       `json:"-"`
	Name   string       `json:"name"`
	Weeks  int          `json:"weeks"`
	Days   []ProgramDay `json:"days"`
	// StartedAt is set on the one the user follows, at most one.
	StartedAt *time.Time `json:"startedAt"`
	// Last is the furthest day done since it was started, nil for none: the next one comes after it.
	Last      *ProgramSession `json:"last"`
	CreatedAt time.Time       `json:"-"`
}

// ProgramDay is a workout of each week. Day is its place in the week, with holes where a routine was deleted.
type ProgramDay struct {
	Day       int    `json:"day"`
	RoutineID string `json:"routineId"`
}

// ProgramSession is a day done: Week from 0, Day a ProgramDay's.
type ProgramSession struct {
	Week   int       `json:"week"`
	Day    int       `json:"day"`
	DoneAt time.Time `json:"doneAt"`
}

// ProgramRef is the day of a program a workout is.
type ProgramRef struct {
	ID   string `json:"id"`
	Week int    `json:"week"`
	Day  int    `json:"day"`
}

// ProgramRepository keeps programs, always scoped to their user: someone else's is ErrNotFound. PutWorkout writes the
// days done.
type ProgramRepository interface {
	// ListPrograms returns the user's programs, oldest first.
	ListPrograms(ctx context.Context, userID string) ([]Program, error)
	CreateProgram(ctx context.Context, p Program) (Program, error)
	// UpdateProgram replaces the program's name, weeks and days; it stays where it is at.
	UpdateProgram(ctx context.Context, p Program) (Program, error)
	DeleteProgram(ctx context.Context, userID, id string) error
	// StartProgram makes it the one followed, from its first day, in place of any other.
	StartProgram(ctx context.Context, userID, id string) error
	StopProgram(ctx context.Context, userID, id string) error
}
