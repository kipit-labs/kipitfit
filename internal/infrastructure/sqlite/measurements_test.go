package sqlite

import (
	"context"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/accounts"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

// Measurements come back oldest first, per user, and go away with their user.
func TestMeasurements(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	ana, _ := s.CreateUser(ctx, domain.User{Account: accounts.Account{Email: "ana@b.c", Name: "Ana", PasswordHash: "h"}})
	bo, _ := s.CreateUser(ctx, domain.User{Account: accounts.Account{Email: "bo@b.c", Name: "Bo", PasswordHash: "h"}})
	day := time.Date(2026, 11, 20, 8, 0, 0, 0, time.FixedZone("CET", 3600))

	late, err := s.CreateMeasurement(ctx, domain.Measurement{UserID: ana.ID, Kind: domain.MeasureWeight, Value: 80_500, MeasuredAt: day.AddDate(0, 0, 1)})
	if err != nil || late.ID == "" {
		t.Fatalf("create = %+v, %v", late, err)
	}
	early, _ := s.CreateMeasurement(ctx, domain.Measurement{UserID: ana.ID, Kind: domain.MeasureWaist, Value: 820, MeasuredAt: day})
	_, _ = s.CreateMeasurement(ctx, domain.Measurement{UserID: bo.ID, Kind: domain.MeasureWeight, Value: 70_000, MeasuredAt: day})

	list, err := s.ListMeasurements(ctx, ana.ID)
	if err != nil || len(list) != 2 || list[0].ID != early.ID || list[1].ID != late.ID {
		t.Fatalf("list = %+v, %v", list, err)
	}
	if !list[0].MeasuredAt.Equal(day) || list[0].Kind != domain.MeasureWaist || list[0].Value != 820 {
		t.Errorf("round trip = %+v", list[0])
	}
	got, err := s.GetMeasurement(ctx, late.ID)
	if err != nil || got.UserID != ana.ID || got.Value != 80_500 {
		t.Errorf("get = %+v, %v", got, err)
	}
	if err := s.DeleteMeasurement(ctx, late.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetMeasurement(ctx, late.ID); !domain.IsKind(err, domain.ErrNotFound) {
		t.Errorf("deleted: %v", err)
	}
	if _, err := s.CreateMeasurement(ctx, domain.Measurement{UserID: ana.ID, Kind: domain.MeasureWeight, Value: 0, MeasuredAt: day}); err == nil {
		t.Error("a zero value got in")
	}
}
