package measurements

import (
	"context"
	"strconv"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

// fakeRepo keeps measurements in memory, in insertion order.
type fakeRepo struct{ rows []domain.Measurement }

func (f *fakeRepo) ListMeasurements(_ context.Context, userID string) ([]domain.Measurement, error) {
	var out []domain.Measurement
	for _, m := range f.rows {
		if m.UserID == userID {
			out = append(out, m)
		}
	}
	return out, nil
}

func (f *fakeRepo) CreateMeasurement(_ context.Context, m domain.Measurement) (domain.Measurement, error) {
	m.ID = strconv.Itoa(len(f.rows) + 1)
	f.rows = append(f.rows, m)
	return m, nil
}

func (f *fakeRepo) GetMeasurement(_ context.Context, id string) (domain.Measurement, error) {
	for _, m := range f.rows {
		if m.ID == id {
			return m, nil
		}
	}
	return domain.Measurement{}, domain.ErrNotFound
}

func (f *fakeRepo) DeleteMeasurement(_ context.Context, id string) error {
	for i, m := range f.rows {
		if m.ID == id {
			f.rows = append(f.rows[:i], f.rows[i+1:]...)
		}
	}
	return nil
}
