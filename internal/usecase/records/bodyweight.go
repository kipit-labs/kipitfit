package records

import (
	"context"
	"time"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

// bodyweights are a user's weigh-ins, oldest first.
type bodyweights []domain.Measurement

// at is the bodyweight of a workout started at t: the last weigh-in on or
// before its day, else the first one ever; 0 with none. The app logs a day's
// weigh-in at its local noon, so "on or before its day" is "up to 12 h after t".
func (b bodyweights) at(t time.Time) int {
	if len(b) == 0 {
		return 0
	}
	v := b[0].Value
	for _, m := range b {
		if m.MeasuredAt.After(t.Add(12 * time.Hour)) {
			break
		}
		v = m.Value
	}
	return v
}

// bodyweights returns userID's weigh-ins.
func (s *Service) bodyweights(ctx context.Context, userID string) (bodyweights, error) {
	ms, err := s.measures.ListMeasurements(ctx, userID)
	if err != nil {
		return nil, err
	}
	var out bodyweights
	for _, m := range ms {
		if m.Kind == domain.MeasureWeight {
			out = append(out, m)
		}
	}
	return out, nil
}

// exerciseSets is the user's sets of the exercises, each with the bodyweight
// of its day when withBodyweight. Only the user sees their bodyweight count:
// volume ÷ reps would tell it to anyone else.
func (s *Service) exerciseSets(ctx context.Context, userID string, exerciseIDs []string, withBodyweight bool) ([]domain.LoggedSet, error) {
	rows, err := s.workouts.ExerciseSets(ctx, userID, exerciseIDs)
	if err != nil || !withBodyweight {
		return rows, err
	}
	bw, err := s.bodyweights(ctx, userID)
	if err != nil {
		return nil, err
	}
	for i := range rows {
		rows[i].BodyweightG = bw.at(rows[i].StartedAt)
	}
	return rows, nil
}

// WithBodyweight adds to each of userID's workouts the weight their bodyweight
// moved: all of it under a weighted bodyweight exercise, less the assistance
// under an assisted one. The stored volume leaves it out, so a new weigh-in
// changes nothing stored.
func (s *Service) WithBodyweight(ctx context.Context, userID string, ws []domain.Workout) error {
	bw, err := s.bodyweights(ctx, userID)
	if err != nil || len(bw) == 0 {
		return err
	}
	for i := range ws {
		ws[i].VolumeG += bodyweightVolume(ws[i], bw.at(ws[i].StartedAt))
	}
	return nil
}

func bodyweightVolume(w domain.Workout, bw int) int {
	g := 0
	for _, e := range w.Exercises {
		if e.Exercise == nil {
			continue
		}
		for _, set := range e.Sets {
			if set.Type == domain.SetWarmup || set.Reps == nil {
				continue
			}
			switch e.Exercise.Kind {
			case domain.KindWeightedBodyweight:
				g += bw * *set.Reps
			case domain.KindAssistedBodyweight:
				assist := 0
				if set.WeightG != nil {
					assist = *set.WeightG
				}
				g += max(bw-assist, 0) * *set.Reps
			}
		}
	}
	return g
}
