package sqlite

import (
	"context"
	"time"

	"github.com/uptrace/bun"

	"github.com/kipit-labs/kipitfit/internal/domain"
	"github.com/kipit-labs/kipitfit/internal/ids"
)

type measurementRow struct {
	bun.BaseModel `bun:"table:measurements,alias:m"`

	ID         string `bun:"id,pk"`
	UserID     string
	Kind       string
	Value      int
	MeasuredAt time.Time
}

func (r measurementRow) domain() domain.Measurement {
	return domain.Measurement{ID: r.ID, UserID: r.UserID, Kind: domain.MeasureKind(r.Kind), Value: r.Value, MeasuredAt: r.MeasuredAt}
}

func (s *Store) ListMeasurements(ctx context.Context, userID string) ([]domain.Measurement, error) {
	var rows []measurementRow
	if err := s.db.NewSelect().Model(&rows).Where("user_id = ?", userID).Order("measured_at", "id").Scan(ctx); err != nil {
		return nil, mapErr(err)
	}
	out := make([]domain.Measurement, len(rows))
	for i, r := range rows {
		out[i] = r.domain()
	}
	return out, nil
}

func (s *Store) CreateMeasurement(ctx context.Context, m domain.Measurement) (domain.Measurement, error) {
	r := measurementRow{ID: ids.New(), UserID: m.UserID, Kind: string(m.Kind), Value: m.Value, MeasuredAt: m.MeasuredAt.UTC()}
	if _, err := s.db.NewInsert().Model(&r).Exec(ctx); err != nil {
		return domain.Measurement{}, mapErr(err)
	}
	return r.domain(), nil
}

func (s *Store) GetMeasurement(ctx context.Context, id string) (domain.Measurement, error) {
	var r measurementRow
	if err := s.db.NewSelect().Model(&r).Where("id = ?", id).Scan(ctx); err != nil {
		return domain.Measurement{}, mapErr(err)
	}
	return r.domain(), nil
}

func (s *Store) DeleteMeasurement(ctx context.Context, id string) error {
	_, err := s.db.NewDelete().Model((*measurementRow)(nil)).Where("id = ?", id).Exec(ctx)
	return mapErr(err)
}
