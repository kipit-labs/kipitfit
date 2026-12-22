package mcp

import (
	"cmp"
	"context"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

type folder struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type routineSummary struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	FolderID   string   `json:"folderId,omitempty"`
	LastDoneAt string   `json:"lastDoneAt,omitempty" jsonschema:"left out when never done"`
	Exercises  []string `json:"exercises" jsonschema:"their names, in order"`
}

type routinesOut struct {
	Folders  []folder         `json:"folders"`
	Routines []routineSummary `json:"routines"`
}

func (t *tools) listRoutines(ctx context.Context, me domain.User, _ struct{}) (routinesOut, error) {
	list, err := t.Routines.ListRoutines(ctx, me)
	if err != nil {
		return routinesOut{}, err
	}
	out := routinesOut{Folders: []folder{}, Routines: []routineSummary{}}
	for _, f := range list.Folders {
		out.Folders = append(out.Folders, folder{f.ID, f.Name})
	}
	for _, r := range list.Routines {
		s := routineSummary{ID: r.ID, Name: r.Name, FolderID: r.FolderID, LastDoneAt: lastDone(r), Exercises: []string{}}
		for _, e := range r.Exercises {
			s.Exercises = append(s.Exercises, nameOf(e.Exercise))
		}
		out.Routines = append(out.Routines, s)
	}
	return out, nil
}

func lastDone(r domain.Routine) string {
	if r.LastDoneAt == nil {
		return ""
	}
	return at(*r.LastDoneAt)
}

type targetSet struct {
	Type      domain.SetType `json:"type,omitempty" jsonschema:"normal (when left out), warmup, drop or failure"`
	WeightKg  *float64       `json:"weightKg,omitempty" jsonschema:"added to the bodyweight for a weighted_bodyweight exercise, taken off it for an assisted_bodyweight one"`
	RepsMin   *int           `json:"repsMin,omitempty" jsonschema:"the same as repsMax for an exact number"`
	RepsMax   *int           `json:"repsMax,omitempty"`
	DurationS *int           `json:"durationS,omitempty"`
	DistanceM *int           `json:"distanceM,omitempty"`
}

// routineExercise is both read and written, so an agent can give back what it read, changed.
type routineExercise struct {
	ExerciseID string      `json:"exerciseId" jsonschema:"one of search_exercises'"`
	Name       string      `json:"name,omitempty" jsonschema:"to read; ignored when writing"`
	Superset   string      `json:"superset,omitempty" jsonschema:"one letter, A to Z, shared by the exercises done in turn"`
	RestS      *int        `json:"restS,omitempty" jsonschema:"seconds of rest after each set; the app's default when left out"`
	Notes      string      `json:"notes,omitempty" jsonschema:"1000 characters at most"`
	Sets       []targetSet `json:"sets" jsonschema:"each set's target, with only the values the exercise's kind takes; any of them may be left out"`
}

type routineOut struct {
	ID         string            `json:"id"`
	Name       string            `json:"name"`
	Notes      string            `json:"notes,omitempty"`
	FolderID   string            `json:"folderId,omitempty"`
	LastDoneAt string            `json:"lastDoneAt,omitempty" jsonschema:"left out when never done"`
	Unit       domain.Unit       `json:"unit" jsonschema:"kg or lb: the one the person uses; weights here are in kg"`
	Exercises  []routineExercise `json:"exercises"`
}

func routineOf(r domain.Routine, unit domain.Unit) routineOut {
	out := routineOut{ID: r.ID, Name: r.Name, Notes: r.Notes, FolderID: r.FolderID, LastDoneAt: lastDone(r), Unit: unit, Exercises: []routineExercise{}}
	for _, e := range r.Exercises {
		re := routineExercise{ExerciseID: e.ExerciseID, Name: nameOf(e.Exercise), Superset: e.Superset, RestS: e.RestS, Notes: e.Notes, Sets: []targetSet{}}
		for _, s := range e.Sets {
			re.Sets = append(re.Sets, targetSet{Type: s.Type, WeightKg: kgOf(s.WeightG), RepsMin: s.RepsMin, RepsMax: s.RepsMax,
				DurationS: s.DurationS, DistanceM: s.DistanceM})
		}
		out.Exercises = append(out.Exercises, re)
	}
	return out
}

func (t *tools) getRoutine(ctx context.Context, me domain.User, in idIn) (routineOut, error) {
	r, err := t.Routines.GetRoutine(ctx, me, in.ID)
	if err != nil {
		return routineOut{}, missing(err, noRoutine)
	}
	return routineOf(r, me.Unit), nil
}

const noExerciseOrFolder = inputError("no such exercise or folder: search_exercises and list_routines have the ids")

type createRoutineIn struct {
	Name      string            `json:"name" jsonschema:"1 to 100 characters"`
	Notes     string            `json:"notes,omitempty" jsonschema:"1000 characters at most"`
	FolderID  string            `json:"folderId,omitempty" jsonschema:"one of list_routines' folders; in none when left out"`
	Exercises []routineExercise `json:"exercises" jsonschema:"in order, 50 at most, with 50 sets each at most"`
}

func plan(list []routineExercise) []domain.RoutineExercise {
	out := make([]domain.RoutineExercise, len(list))
	for i, e := range list {
		re := domain.RoutineExercise{ExerciseID: e.ExerciseID, Superset: e.Superset, RestS: e.RestS, Notes: e.Notes, Sets: []domain.RoutineSet{}}
		for _, s := range e.Sets {
			re.Sets = append(re.Sets, domain.RoutineSet{Type: cmp.Or(s.Type, domain.SetNormal), WeightG: gramsOf(s.WeightKg), RepsMin: s.RepsMin,
				RepsMax: s.RepsMax, DurationS: s.DurationS, DistanceM: s.DistanceM})
		}
		out[i] = re
	}
	return out
}

func (t *tools) createRoutine(ctx context.Context, me domain.User, in createRoutineIn) (routineOut, error) {
	r, err := t.Routines.CreateRoutine(ctx, me, domain.Routine{Name: in.Name, Notes: in.Notes, FolderID: in.FolderID, Exercises: plan(in.Exercises)})
	if err != nil {
		return routineOut{}, missing(err, noExerciseOrFolder)
	}
	return routineOf(r, me.Unit), nil
}

type updateRoutineIn struct {
	ID        string            `json:"id" jsonschema:"one of list_routines'"`
	Name      string            `json:"name,omitempty" jsonschema:"1 to 100 characters"`
	Notes     *string           `json:"notes,omitempty" jsonschema:"1000 characters at most; empty for none"`
	FolderID  *string           `json:"folderId,omitempty" jsonschema:"one of list_routines' folders; empty for none"`
	Exercises []routineExercise `json:"exercises,omitempty" jsonschema:"all of the routine's, in order: they take the place of those there, so give back get_routine's with the changes"`
}

type routineChange struct {
	Was routineOut `json:"was"`
	Now routineOut `json:"now"`
}

func (t *tools) updateRoutine(ctx context.Context, me domain.User, in updateRoutineIn) (routineChange, error) {
	old, err := t.Routines.GetRoutine(ctx, me, in.ID)
	if err != nil {
		return routineChange{}, missing(err, noRoutine)
	}
	next := domain.Routine{Name: cmp.Or(in.Name, old.Name), Notes: old.Notes, FolderID: old.FolderID, Exercises: old.Exercises}
	was := routineOf(old, me.Unit)
	if in.Notes != nil {
		next.Notes = *in.Notes
	}
	if in.FolderID != nil {
		next.FolderID = *in.FolderID
	}
	if in.Exercises != nil {
		next.Exercises = plan(in.Exercises)
	}
	r, err := t.Routines.UpdateRoutine(ctx, me, old.ID, next)
	if err != nil {
		return routineChange{}, missing(err, noExerciseOrFolder)
	}
	return routineChange{Was: was, Now: routineOf(r, me.Unit)}, nil
}
