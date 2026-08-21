package domain

import (
	"strings"
	"time"
)

type LaunchProgramStatus string

const (
	LaunchProgramDraft    LaunchProgramStatus = "draft"
	LaunchProgramActive   LaunchProgramStatus = "active"
	LaunchProgramArchived LaunchProgramStatus = "archived"
)

type LaunchProgram struct {
	ID                    string              `json:"id"`
	Code                  string              `json:"code"`
	Name                  string              `json:"name"`
	Status                LaunchProgramStatus `json:"status"`
	LandingDeviation      LandingEnvelope     `json:"landing_deviation"`
	MaxMissionDuration    time.Duration       `json:"max_mission_duration"`
	AnomalyReviewDeadline time.Duration       `json:"anomaly_review_deadline"`
	BusinessTimezone      string              `json:"business_timezone"`
	CreatedAt             time.Time           `json:"created_at"`
	UpdatedAt             time.Time           `json:"updated_at"`
	Version               int64               `json:"version"`
}

func (s LaunchProgram) Validate() error {
	if strings.TrimSpace(s.Code) == "" {
		return FieldError{Field: "code", Message: "is required"}
	}
	if strings.TrimSpace(s.Name) == "" {
		return FieldError{Field: "name", Message: "is required"}
	}
	if err := s.LandingDeviation.Validate(); err != nil {
		return err
	}
	if s.MaxMissionDuration <= 0 || s.MaxMissionDuration > 14*24*time.Hour {
		return FieldError{Field: "max_mission_duration", Message: "must be between zero and fourteen days"}
	}
	if s.AnomalyReviewDeadline <= 0 || s.AnomalyReviewDeadline > 7*24*time.Hour {
		return FieldError{Field: "anomaly_review_deadline", Message: "must be between zero and seven days"}
	}
	if _, err := time.LoadLocation(s.BusinessTimezone); err != nil {
		return FieldError{Field: "business_timezone", Message: "is invalid"}
	}
	switch s.Status {
	case LaunchProgramDraft, LaunchProgramActive, LaunchProgramArchived:
		return nil
	default:
		return FieldError{Field: "status", Message: "is invalid"}
	}
}

func (s LaunchProgram) CanAcceptRecoveryMissions() bool { return s.Status == LaunchProgramActive }

func (s LaunchProgram) MissionWithinLimit(startAt, finishAt time.Time) bool {
	return finishAt.After(startAt) && finishAt.Sub(startAt) <= s.MaxMissionDuration
}

func (s LaunchProgram) IsClosed() bool { return s.Status == LaunchProgramArchived }
