package domain

import (
	"context"
	"io"
	"time"
)

// ImportSource is the app a workout export comes from.
type ImportSource string

const (
	SourceHevy   ImportSource = "hevy"
	SourceStrong ImportSource = "strong"
)

var ErrImportFormat = Coded(ErrInvalid, "import_format", "not a Hevy or Strong CSV export")

// ImportedExercise is an exercise of an exported workout, by the name the
// other app gave it, with its sets in grams, seconds and metres.
type ImportedExercise struct {
	Name     string
	Superset string
	Notes    string
	Sets     []WorkoutSet
}

type ImportedWorkout struct {
	Title     string
	Notes     string
	StartedAt time.Time
	EndedAt   time.Time
	Exercises []ImportedExercise
}

// WorkoutFile is a parsed export, oldest workout first.
type WorkoutFile struct {
	Source   ImportSource
	Workouts []ImportedWorkout
}

// WorkoutFileParser reads a Hevy or Strong CSV export. Weights without a
// stated unit are in unit; times without a zone are in loc.
type WorkoutFileParser interface {
	ParseWorkouts(data []byte, unit Unit, loc *time.Location) (WorkoutFile, error)
}

// ImportMappingRepository remembers which exercise a name from another app
// was imported as, per user, for the next import.
type ImportMappingRepository interface {
	ImportMappings(ctx context.Context, userID string) (map[string]string, error)
	SaveImportMappings(ctx context.Context, userID string, byName map[string]string) error
}

// WorkoutFileWriter writes workouts as a Hevy CSV export, its times in loc:
// the export other apps (and this one) import.
type WorkoutFileWriter interface {
	WriteWorkouts(w io.Writer, workouts []ImportedWorkout, loc *time.Location) error
}
