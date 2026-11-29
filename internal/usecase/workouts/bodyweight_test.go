package workouts

import (
	"context"
	"testing"
	"time"

	"github.com/kipit-labs/kipitfit/internal/domain"
	"github.com/kipit-labs/kipitfit/internal/ids"
	"github.com/kipit-labs/kipitfit/internal/usecase/records"
)

// The bodyweight of the workout's day counts in your volume and records, and
// only yours: a friend would read it off volume ÷ reps.
func TestBodyweightCounts(t *testing.T) {
	ctx := context.Background()
	c := newEnv()
	weighted, assisted := c.byKind[domain.KindWeightedBodyweight], c.byKind[domain.KindAssistedBodyweight]
	day := time.Date(2026, 11, 20, 18, 0, 0, 0, time.UTC)
	weigh := func(g int, at time.Time) {
		c.measures.rows = append(c.measures.rows, domain.Measurement{UserID: c.me.ID, Kind: domain.MeasureWeight, Value: g, MeasuredAt: at})
	}
	put := func(at time.Time, sets ...domain.WorkoutSet) records.WorkoutView {
		t.Helper()
		v, err := c.PutWorkout(ctx, c.me, ids.New(), domain.Workout{Title: "Pull", StartedAt: at, EndedAt: at.Add(time.Hour), Exercises: []domain.WorkoutExercise{
			{ExerciseID: weighted.ID, Sets: sets},
			{ExerciseID: assisted.ID, Sets: []domain.WorkoutSet{{Type: domain.SetNormal, WeightG: ptr(30000), Reps: ptr(6)}}},
		}})
		if err != nil {
			t.Fatal(err)
		}
		return v
	}

	// No weigh-in yet: the added weight alone, as before.
	first := put(day.AddDate(0, 0, -7), domain.WorkoutSet{Type: domain.SetNormal, WeightG: ptr(10000), Reps: ptr(8)})
	if first.VolumeG != 80000 {
		t.Errorf("without a bodyweight: %d", first.VolumeG)
	}

	weigh(70000, day.AddDate(0, 0, -10).Add(-6*time.Hour)) // the first weigh-in also stands for the days before it
	weigh(80000, day.Add(-6*time.Hour))                    // the workout's day, at noon
	weigh(90000, day.AddDate(0, 0, 1).Add(-6*time.Hour))   // the day after: not this workout's
	v := put(day,
		domain.WorkoutSet{Type: domain.SetWarmup, Reps: ptr(5)},
		domain.WorkoutSet{Type: domain.SetNormal, WeightG: ptr(10000), Reps: ptr(8)},
		domain.WorkoutSet{Type: domain.SetNormal, Reps: ptr(12)})
	// 10 kg × 8 stored; 80 kg × 20 reps; (80 − 30) kg × 6 assisted.
	if want := 80000 + 80000*20 + 50000*6; v.VolumeG != want {
		t.Errorf("volume = %d, want %d", v.VolumeG, want)
	}
	got := map[records.RecordKind]int{}
	for _, r := range v.Records {
		got[r.Kind] = r.Value
	}
	// The week before counted 70 kg: (70 + 10) × 8 for both volumes, e1RM 80 kg × 8.
	if got[records.RecordSetVolume] != 80000*12 || got[records.RecordSessionVolume] != 90000*8+80000*12 || got[records.RecordE1RM] != 114000 {
		t.Errorf("records = %v", got)
	}
	again, _ := c.GetWorkout(ctx, c.me, first.ID)
	if again.VolumeG != 80000+70000*8+40000*6 {
		t.Errorf("the week before, read again: %d", again.VolumeG)
	}

	// A friend sees the added weights only, and no e1RM.
	seen, err := c.GetWorkout(ctx, c.friend, v.ID)
	if err != nil {
		t.Fatal(err)
	}
	if seen.VolumeG != 80000 {
		t.Errorf("a friend sees volume %d", seen.VolumeG)
	}
	for _, r := range seen.Records {
		if r.Kind == records.RecordE1RM {
			t.Errorf("a friend sees an e1RM: %+v", r)
		}
	}

	st, _ := c.Stats(ctx, c.me, day.AddDate(0, 0, -1))
	if len(st) != 1 || st[0].VolumeG != v.VolumeG {
		t.Errorf("stats = %+v", st)
	}
}
