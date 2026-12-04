package measurements

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/kipit-labs/kipitid/accounts"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

func TestMeasurements(t *testing.T) {
	ctx := context.Background()
	repo := &fakeRepo{}
	s := NewService(repo)
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	ana, bo := domain.User{Account: accounts.Account{ID: "ana"}}, domain.User{Account: accounts.Account{ID: "bo"}}

	for name, c := range map[string]struct {
		kind  domain.MeasureKind
		value int
		at    time.Time
		want  error
	}{
		"weight":                   {domain.MeasureWeight, 80_500, now, nil},
		"tomorrow's, a zone ahead": {domain.MeasureWaist, 820, now.Add(23 * time.Hour), nil},
		"unknown kind":             {"height", 1800, now, domain.ErrMeasureKind},
		"zero":                     {domain.MeasureWeight, 0, now, domain.ErrMeasureValue},
		"over 100 %":               {domain.MeasureBodyFat, 1001, now, domain.ErrMeasureValue},
		"over 3 m":                 {domain.MeasureChest, 3001, now, domain.ErrMeasureValue},
		"over 1 t":                 {domain.MeasureWeight, domain.MaxWeightG + 1, now, domain.ErrMeasureValue},
		"two days ahead":           {domain.MeasureWeight, 80_000, now.Add(48 * time.Hour), domain.ErrMeasureDate},
		"no date":                  {domain.MeasureWeight, 80_000, time.Time{}, domain.ErrMeasureDate},
	} {
		if _, err := s.Add(ctx, ana, c.kind, c.value, c.at); !errors.Is(err, c.want) {
			t.Errorf("%s: %v, want %v", name, err, c.want)
		}
	}
	list, _ := s.List(ctx, ana)
	if len(list) != 2 {
		t.Fatalf("list = %+v", list)
	}
	if err := s.Delete(ctx, bo, list[0].ID); !domain.IsKind(err, domain.ErrNotFound) {
		t.Errorf("someone else's: %v", err)
	}
	if err := s.Delete(ctx, ana, list[0].ID); err != nil {
		t.Fatal(err)
	}
	if list, _ := s.List(ctx, ana); len(list) != 1 {
		t.Errorf("after delete: %+v", list)
	}
}
