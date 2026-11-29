// Package measurements keeps a user's body measurements: bodyweight, body fat
// and lengths.
package measurements

import (
	"context"
	"time"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

// Service keeps body measurements.
type Service struct {
	repo domain.MeasurementRepository
	now  func() time.Time
}

func NewService(repo domain.MeasurementRepository) *Service {
	return &Service{repo: repo, now: time.Now}
}

// List returns your measurements, oldest first.
func (s *Service) List(ctx context.Context, me domain.User) ([]domain.Measurement, error) {
	return s.repo.ListMeasurements(ctx, me.ID)
}

// Add records a value; a day ahead is allowed for time zones, no more.
func (s *Service) Add(ctx context.Context, me domain.User, kind domain.MeasureKind, value int, at time.Time) (domain.Measurement, error) {
	switch {
	case !kind.Valid():
		return domain.Measurement{}, domain.ErrMeasureKind
	case value <= 0 || value > kind.Max():
		return domain.Measurement{}, domain.ErrMeasureValue
	case at.IsZero() || at.After(s.now().Add(24*time.Hour)):
		return domain.Measurement{}, domain.ErrMeasureDate
	}
	return s.repo.CreateMeasurement(ctx, domain.Measurement{UserID: me.ID, Kind: kind, Value: value, MeasuredAt: at})
}

// Delete removes one of your measurements; anyone else's is not found.
func (s *Service) Delete(ctx context.Context, me domain.User, id string) error {
	m, err := s.repo.GetMeasurement(ctx, id)
	if err != nil {
		return err
	}
	if m.UserID != me.ID {
		return domain.ErrNotFound
	}
	return s.repo.DeleteMeasurement(ctx, id)
}
