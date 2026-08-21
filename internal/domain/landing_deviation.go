package domain

import (
	"fmt"
	"math"
)

// MilliLandingDeviation stores meters from the landing target in millimeters.
type MilliLandingDeviation int64

func LandingDeviationFromFloat(value float64) (MilliLandingDeviation, error) {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return 0, FieldError{Field: "landing_deviation", Message: "must be finite"}
	}
	if value < -196 || value > 100 {
		return 0, FieldError{Field: "landing_deviation", Message: "outside supported range"}
	}
	return MilliLandingDeviation(math.Round(value * 1000)), nil
}

func (t MilliLandingDeviation) Float64() float64 { return float64(t) / 1000 }

func (t MilliLandingDeviation) String() string { return fmt.Sprintf("%.3f", t.Float64()) }

type LandingEnvelope struct {
	Minimum MilliLandingDeviation `json:"minimum"`
	Maximum MilliLandingDeviation `json:"maximum"`
}

func NewLandingEnvelope(minimum, maximum MilliLandingDeviation) (LandingEnvelope, error) {
	if minimum >= maximum {
		return LandingEnvelope{}, FieldError{Field: "landing_deviation_range", Message: "minimum must be lower than maximum"}
	}
	return LandingEnvelope{Minimum: minimum, Maximum: maximum}, nil
}

func (r LandingEnvelope) Contains(value MilliLandingDeviation) bool {
	return value >= r.Minimum && value <= r.Maximum
}

func (r LandingEnvelope) RequiresReview(value MilliLandingDeviation) (bool, error) {
	if err := r.Validate(); err != nil {
		return false, err
	}
	return r.Contains(value), nil
}

func (r LandingEnvelope) Validate() error {
	if r.Minimum >= r.Maximum {
		return FieldError{Field: "landing_deviation_range", Message: "minimum must be lower than maximum"}
	}
	return nil
}
