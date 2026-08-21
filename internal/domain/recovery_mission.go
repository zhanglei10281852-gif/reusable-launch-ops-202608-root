package domain

import (
	"strings"
	"time"
)

type RecoveryMissionState string

const (
	RecoveryMissionPlanned   RecoveryMissionState = "planned"
	RecoveryMissionCleared   RecoveryMissionState = "cleared"
	RecoveryMissionLaunched  RecoveryMissionState = "in_flight"
	RecoveryMissionRecovered RecoveryMissionState = "recovered"
	RecoveryMissionClosed    RecoveryMissionState = "closed"
	RecoveryMissionCancelled RecoveryMissionState = "cancelled"
)

type RecoveryMission struct {
	ID                  string               `json:"id"`
	LaunchProgramID     string               `json:"launch_program_id"`
	LaunchSiteID        string               `json:"launch_site_id"`
	RecoverySiteID      string               `json:"recovery_site_id"`
	RecoveryFleetID     string               `json:"recovery_fleet_id"`
	MissionCode         string               `json:"mission_code"`
	State               RecoveryMissionState `json:"state"`
	LaunchWindowOpensAt time.Time            `json:"launch_window_opens_at"`
	RecoveryDeadlineAt  time.Time            `json:"recovery_deadline_at"`
	LaunchedAt          *time.Time           `json:"launched_at,omitempty"`
	RecoveredAt         *time.Time           `json:"recovered_at,omitempty"`
	ClosedAt            *time.Time           `json:"closed_at,omitempty"`
	TotalRecoveryMassKg int                  `json:"total_recovery_mass_kg"`
	CreatedAt           time.Time            `json:"created_at"`
	UpdatedAt           time.Time            `json:"updated_at"`
	Version             int64                `json:"version"`
}

type RecoveryMissionBooster struct {
	RecoveryMissionID string
	BoosterStageID    string
	AddedAt           time.Time
}

func (s RecoveryMission) Validate() error {
	if strings.TrimSpace(s.LaunchProgramID) == "" || strings.TrimSpace(s.LaunchSiteID) == "" || strings.TrimSpace(s.RecoverySiteID) == "" {
		return FieldError{Field: "recovery_mission", Message: "program, launch site and recovery site are required"}
	}
	if s.LaunchSiteID == s.RecoverySiteID {
		return FieldError{Field: "recovery_site_id", Message: "must differ from launch site"}
	}
	if strings.TrimSpace(s.MissionCode) == "" || strings.TrimSpace(s.RecoveryFleetID) == "" {
		return FieldError{Field: "recovery_mission", Message: "mission code and recovery fleet are required"}
	}
	if !s.RecoveryDeadlineAt.After(s.LaunchWindowOpensAt) {
		return FieldError{Field: "recovery_deadline_at", Message: "must be after launch window opening"}
	}
	if s.TotalRecoveryMassKg < 1 {
		return FieldError{Field: "total_recovery_mass_kg", Message: "must be positive"}
	}
	return validateRecoveryMissionState(s.State)
}

func validateRecoveryMissionState(state RecoveryMissionState) error {
	switch state {
	case RecoveryMissionPlanned, RecoveryMissionCleared, RecoveryMissionLaunched, RecoveryMissionRecovered, RecoveryMissionClosed, RecoveryMissionCancelled:
		return nil
	default:
		return FieldError{Field: "recovery_mission_state", Message: "is invalid"}
	}
}

func (s RecoveryMissionState) IsTerminal() bool {
	return s == RecoveryMissionClosed || s == RecoveryMissionCancelled
}

func (s *RecoveryMission) Transition(to RecoveryMissionState, now time.Time) error {
	allowed := map[RecoveryMissionState]map[RecoveryMissionState]bool{
		RecoveryMissionPlanned:   {RecoveryMissionCleared: true, RecoveryMissionCancelled: true},
		RecoveryMissionCleared:   {RecoveryMissionLaunched: true, RecoveryMissionCancelled: true},
		RecoveryMissionLaunched:  {RecoveryMissionRecovered: true},
		RecoveryMissionRecovered: {RecoveryMissionClosed: true},
	}
	if !allowed[s.State][to] {
		return TransitionError{Entity: "recovery_mission", From: string(s.State), To: string(to)}
	}
	now = now.UTC()
	switch to {
	case RecoveryMissionLaunched:
		s.LaunchedAt = &now
	case RecoveryMissionRecovered:
		s.RecoveredAt = &now
	case RecoveryMissionClosed:
		s.ClosedAt = &now
	}
	s.State = to
	s.UpdatedAt = now
	return nil
}
