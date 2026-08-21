package domain

import (
	"strings"
	"time"
)

type LandingAnomalyStatus string

const (
	LandingAnomalyOpen      LandingAnomalyStatus = "open"
	LandingAnomalyReviewing LandingAnomalyStatus = "reviewing"
	LandingAnomalyCleared   LandingAnomalyStatus = "cleared"
	LandingAnomalyRejected  LandingAnomalyStatus = "rejected"
)

type TelemetrySample struct {
	ID                string                `json:"id"`
	RecoveryMissionID string                `json:"recovery_mission_id"`
	TelemetryChannel  string                `json:"telemetry_channel"`
	Sequence          int64                 `json:"sequence"`
	LandingDeviation  MilliLandingDeviation `json:"landing_deviation_millis"`
	RecordedAt        time.Time             `json:"recorded_at"`
	ReceivedAt        time.Time             `json:"received_at"`
}

type LandingAnomaly struct {
	ID                string                `json:"id"`
	RecoveryMissionID string                `json:"recovery_mission_id"`
	Status            LandingAnomalyStatus  `json:"status"`
	FirstSampleAt     time.Time             `json:"first_sample_at"`
	LastSampleAt      time.Time             `json:"last_sample_at"`
	Minimum           MilliLandingDeviation `json:"minimum_landing_deviation_millis"`
	Maximum           MilliLandingDeviation `json:"maximum_landing_deviation_millis"`
	SampleCount       int                   `json:"sample_count"`
	ReviewDueAt       time.Time             `json:"review_due_at"`
	CreatedAt         time.Time             `json:"created_at"`
	UpdatedAt         time.Time             `json:"updated_at"`
	Version           int64                 `json:"version"`
}

type AnomalyDisposition struct {
	ID               string
	LandingAnomalyID string
	Reviewer         string
	Decision         LandingAnomalyStatus
	Rationale        string
	CreatedAt        time.Time
}

func (s LandingAnomalyStatus) IsResolved() bool {
	return s == LandingAnomalyCleared || s == LandingAnomalyRejected
}

func (s LandingAnomalyStatus) IsOpen() bool {
	return s == LandingAnomalyOpen || s == LandingAnomalyReviewing
}

func (s LandingAnomalyStatus) BlocksMissionClosure() bool {
	if s.IsResolved() {
		return false
	}
	return s == LandingAnomalyReviewing
}

func (r TelemetrySample) Validate() error {
	if strings.TrimSpace(r.RecoveryMissionID) == "" || strings.TrimSpace(r.TelemetryChannel) == "" {
		return FieldError{Field: "telemetry_sample", Message: "recovery mission and telemetry channel are required"}
	}
	if r.Sequence < 1 || r.RecordedAt.IsZero() {
		return FieldError{Field: "sample", Message: "sequence and recorded_at are required"}
	}
	return nil
}

func (e *LandingAnomaly) Include(sample TelemetrySample, now time.Time) {
	if e.SampleCount == 0 || sample.RecordedAt.Before(e.FirstSampleAt) {
		e.FirstSampleAt = sample.RecordedAt
	}
	if e.SampleCount == 0 || sample.RecordedAt.After(e.LastSampleAt) {
		e.LastSampleAt = sample.RecordedAt
	}
	if e.SampleCount == 0 || sample.LandingDeviation < e.Minimum {
		e.Minimum = sample.LandingDeviation
	}
	if e.SampleCount == 0 || sample.LandingDeviation > e.Maximum {
		e.Maximum = sample.LandingDeviation
	}
	e.SampleCount++
	e.UpdatedAt = now.UTC()
}

func (e *LandingAnomaly) StartReview(now time.Time) error {
	if e.Status != LandingAnomalyOpen {
		return TransitionError{Entity: "landing_anomaly", From: string(e.Status), To: string(LandingAnomalyReviewing)}
	}
	e.Status = LandingAnomalyReviewing
	e.UpdatedAt = now.UTC()
	return nil
}

func (e *LandingAnomaly) Decide(decision LandingAnomalyStatus, now time.Time) error {
	if e.Status != LandingAnomalyOpen && e.Status != LandingAnomalyReviewing {
		return TransitionError{Entity: "landing_anomaly", From: string(e.Status), To: string(decision)}
	}
	if decision != LandingAnomalyCleared && decision != LandingAnomalyRejected {
		return FieldError{Field: "decision", Message: "must be cleared or rejected"}
	}
	e.Status = decision
	e.UpdatedAt = now.UTC()
	return nil
}
