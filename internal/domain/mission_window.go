package domain

import (
	"strings"
	"time"
)

type MissionWindow struct {
	StartAt  time.Time
	FinishAt time.Time
}

func (w MissionWindow) Duration() time.Duration {
	return w.FinishAt.Sub(w.StartAt)
}

func (w MissionWindow) Validate(program LaunchProgram, stages []BoosterStage, now time.Time) error {
	if w.StartAt.IsZero() || w.FinishAt.IsZero() {
		return FieldError{Field: "mission_window", Message: "start and finish are required"}
	}
	if !w.FinishAt.After(w.StartAt) {
		return FieldError{Field: "finish_at", Message: "must be after start"}
	}
	if w.Duration() > program.MaxMissionDuration {
		return ConflictError{Resource: "recovery_mission", Reason: "mission exceeds program duration limit"}
	}
	if w.StartAt.Before(now.Add(-15 * time.Minute)) {
		return ConflictError{Resource: "recovery_mission", Reason: "mission window is already closed"}
	}
	for _, stage := range stages {
		if !stage.ExpiresAt.After(w.FinishAt) {
			return ConflictError{Resource: "booster_stage", Reason: "stage certification expires before recovery deadline"}
		}
	}
	return nil
}

func ValidateRoute(source, target MissionSite) error {
	if strings.TrimSpace(source.ID) == "" || strings.TrimSpace(target.ID) == "" {
		return FieldError{Field: "route", Message: "launch and recovery sites are required"}
	}
	if source.ID == target.ID {
		return FieldError{Field: "route", Message: "launch and recovery sites must differ"}
	}
	if source.Status != MissionSiteActive || target.Status != MissionSiteActive {
		return ConflictError{Resource: "route", Reason: "both mission sites must be active"}
	}
	return nil
}
