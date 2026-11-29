package domain

import (
	"context"
	"slices"
	"time"
)

// MeasureKind is what a body measurement measures. Its value is an integer in
// the kind's base unit: grams for weight, tenths of a percent for body fat,
// millimetres for the rest.
type MeasureKind string

const (
	MeasureWeight  MeasureKind = "weight"
	MeasureBodyFat MeasureKind = "body_fat"
	MeasureNeck    MeasureKind = "neck"
	MeasureChest   MeasureKind = "chest"
	MeasureWaist   MeasureKind = "waist"
	MeasureHips    MeasureKind = "hips"
	MeasureArmL    MeasureKind = "arm_l"
	MeasureArmR    MeasureKind = "arm_r"
	MeasureThighL  MeasureKind = "thigh_l"
	MeasureThighR  MeasureKind = "thigh_r"
	MeasureCalfL   MeasureKind = "calf_l"
	MeasureCalfR   MeasureKind = "calf_r"
)

var MeasureKinds = []MeasureKind{MeasureWeight, MeasureBodyFat, MeasureNeck, MeasureChest, MeasureWaist, MeasureHips,
	MeasureArmL, MeasureArmR, MeasureThighL, MeasureThighR, MeasureCalfL, MeasureCalfR}

var (
	ErrMeasureKind  = Coded(ErrInvalid, "measurement_kind_invalid", "unknown measurement kind")
	ErrMeasureValue = Coded(ErrInvalid, "measurement_value_invalid", "a measurement is out of range")
	ErrMeasureDate  = Coded(ErrInvalid, "measurement_date_invalid", "a measurement can't be in the future")
)

// Max is the highest value a kind takes, far above any real one: 1 t, 100 %, 3 m.
func (k MeasureKind) Max() int {
	switch k {
	case MeasureWeight:
		return MaxWeightG
	case MeasureBodyFat:
		return 1000
	default:
		return 3000
	}
}

func (k MeasureKind) Valid() bool { return slices.Contains(MeasureKinds, k) }

// Measurement is one value of a user's body on a day.
type Measurement struct {
	ID         string      `json:"id"`
	UserID     string      `json:"-"`
	Kind       MeasureKind `json:"kind"`
	Value      int         `json:"value"`
	MeasuredAt time.Time   `json:"measuredAt"`
}

type MeasurementRepository interface {
	// ListMeasurements returns a user's measurements, oldest first.
	ListMeasurements(ctx context.Context, userID string) ([]Measurement, error)
	// CreateMeasurement sets m's id and returns it.
	CreateMeasurement(ctx context.Context, m Measurement) (Measurement, error)
	GetMeasurement(ctx context.Context, id string) (Measurement, error)
	DeleteMeasurement(ctx context.Context, id string) error
}
