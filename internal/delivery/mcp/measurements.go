package mcp

import (
	"context"
	"slices"
	"time"

	"github.com/kipit-labs/kipitfit/internal/domain"
)

// scaleOf is how many of a kind's stored units one of the agents' makes, and the agents'.
func scaleOf(k domain.MeasureKind) (n int, unit string) {
	switch k {
	case domain.MeasureWeight:
		return 1000, "kg"
	case domain.MeasureBodyFat:
		return 10, "%"
	}
	return 10, "cm"
}

type measurement struct {
	ID         string             `json:"id"`
	Kind       domain.MeasureKind `json:"kind"`
	Value      float64            `json:"value"`
	Unit       string             `json:"unit" jsonschema:"of value: kg, % or cm"`
	MeasuredAt string             `json:"measuredAt"`
}

func measurementOf(m domain.Measurement) measurement {
	n, unit := scaleOf(m.Kind)
	return measurement{ID: m.ID, Kind: m.Kind, Value: float64(m.Value) / float64(n), Unit: unit, MeasuredAt: at(m.MeasuredAt)}
}

type measurementsIn struct {
	Kind domain.MeasureKind `json:"kind,omitempty" jsonschema:"all when left out; weight, body_fat, neck, chest, waist, hips, arm_l, arm_r, thigh_l, thigh_r, calf_l or calf_r"`
	pageIn
}

type measurementsOut struct {
	Unit         domain.Unit   `json:"unit" jsonschema:"kg or lb: the one the person uses; weights here are in kg"`
	Measurements []measurement `json:"measurements"`
	Next         string        `json:"next,omitempty" jsonschema:"there are more: pass it as after"`
}

func (t *tools) listMeasurements(ctx context.Context, me domain.User, in measurementsIn) (measurementsOut, error) {
	if in.Kind != "" && !in.Kind.Valid() {
		return measurementsOut{}, domain.ErrMeasureKind
	}
	all, err := t.Measurements.List(ctx, me)
	if err != nil {
		return measurementsOut{}, err
	}
	if in.Kind != "" {
		all = slices.DeleteFunc(all, func(m domain.Measurement) bool { return m.Kind != in.Kind })
	}
	slices.Reverse(all)
	page, next, err := pageOf(all, func(m domain.Measurement) string { return m.ID }, in.After, measurementsPage)
	if err != nil {
		return measurementsOut{}, err
	}
	out := measurementsOut{Unit: me.Unit, Measurements: []measurement{}, Next: next}
	for _, m := range page {
		out.Measurements = append(out.Measurements, measurementOf(m))
	}
	return out, nil
}

type addMeasurementIn struct {
	Kind  domain.MeasureKind `json:"kind" jsonschema:"weight, body_fat, neck, chest, waist, hips, arm_l, arm_r, thigh_l, thigh_r, calf_l or calf_r (l and r: left and right)"`
	Value float64            `json:"value" jsonschema:"in kg for weight, % for body_fat, cm for the rest"`
	Date  string             `json:"date" jsonschema:"YYYY-MM-DD, the day in the person's time zone"`
}

func (t *tools) addMeasurement(ctx context.Context, me domain.User, in addMeasurementIn) (measurement, error) {
	day, err := time.Parse(time.DateOnly, in.Date)
	if err != nil {
		return measurement{}, inputError("invalid date: a day as YYYY-MM-DD")
	}
	n, _ := scaleOf(in.Kind)
	// shortcut: noon UTC, as no time zone is known (the app sends noon there): shown a day later from UTC+12 on; ask the
	// agent for the zone if someone there needs it.
	m, err := t.Measurements.Add(ctx, me, in.Kind, scaled(in.Value, n), day.Add(12*time.Hour))
	if err != nil {
		return measurement{}, err
	}
	return measurementOf(m), nil
}
