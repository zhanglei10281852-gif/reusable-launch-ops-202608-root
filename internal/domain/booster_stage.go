package domain

import (
	"strings"
	"time"
)

type BoosterStageState string

const (
	BoosterStageHangared    BoosterStageState = "hangared"
	BoosterStageFlightReady BoosterStageState = "flight_ready"
	BoosterStageAssigned    BoosterStageState = "assigned"
	BoosterStageInFlight    BoosterStageState = "in_flight"
	BoosterStageLanded      BoosterStageState = "landed"
	BoosterStageQuarantined BoosterStageState = "quarantined"
	BoosterStageRefurbished BoosterStageState = "refurbished"
	BoosterStageRetired     BoosterStageState = "retired"
)

type BoosterStage struct {
	ID                string            `json:"id"`
	LaunchProgramID   string            `json:"launch_program_id"`
	LaunchSiteID      string            `json:"launch_site_id"`
	SerialNumber      string            `json:"serial_number"`
	VehicleFamily     string            `json:"vehicle_family"`
	FlightCount       int               `json:"flight_count"`
	RecoveryMassKg    int               `json:"recovery_mass_kg"`
	State             BoosterStageState `json:"state"`
	ExpiresAt         time.Time         `json:"expires_at"`
	RecoveryMissionID string            `json:"recovery_mission_id,omitempty"`
	QuarantineNote    string            `json:"quarantine_note,omitempty"`
	CreatedAt         time.Time         `json:"created_at"`
	UpdatedAt         time.Time         `json:"updated_at"`
	Version           int64             `json:"version"`
}

func (b BoosterStage) Validate() error {
	if strings.TrimSpace(b.LaunchProgramID) == "" || strings.TrimSpace(b.LaunchSiteID) == "" {
		return FieldError{Field: "booster_stage", Message: "program and launch site are required"}
	}
	if strings.TrimSpace(b.SerialNumber) == "" || strings.TrimSpace(b.VehicleFamily) == "" {
		return FieldError{Field: "booster_stage", Message: "serial number and vehicle family are required"}
	}
	if b.FlightCount < 1 || b.RecoveryMassKg < 1 {
		return FieldError{Field: "booster_stage", Message: "flight count and recovery mass must be positive"}
	}
	if b.ExpiresAt.IsZero() {
		return FieldError{Field: "expires_at", Message: "is required"}
	}
	return verifyBoosterStageState(b.State)
}

func verifyBoosterStageState(state BoosterStageState) error {
	switch state {
	case BoosterStageHangared, BoosterStageFlightReady, BoosterStageAssigned, BoosterStageInFlight, BoosterStageLanded, BoosterStageQuarantined, BoosterStageRefurbished, BoosterStageRetired:
		return nil
	default:
		return FieldError{Field: "booster_stage_state", Message: "is invalid"}
	}
}

func (s BoosterStageState) IsTerminal() bool {
	return s == BoosterStageRefurbished || s == BoosterStageRetired
}

func (b *BoosterStage) Transition(to BoosterStageState, now time.Time) error {
	allowed := map[BoosterStageState]map[BoosterStageState]bool{
		BoosterStageHangared:    {BoosterStageFlightReady: true, BoosterStageRetired: true},
		BoosterStageFlightReady: {BoosterStageAssigned: true, BoosterStageRetired: true},
		BoosterStageAssigned:    {BoosterStageFlightReady: true, BoosterStageInFlight: true},
		BoosterStageInFlight:    {BoosterStageLanded: true, BoosterStageQuarantined: true},
		BoosterStageLanded:      {BoosterStageRefurbished: true, BoosterStageQuarantined: true},
		BoosterStageQuarantined: {BoosterStageRefurbished: true, BoosterStageRetired: true},
	}
	if !allowed[b.State][to] {
		return TransitionError{Entity: "booster_stage", From: string(b.State), To: string(to)}
	}
	if !b.IsUsableAt(now) && to != BoosterStageRetired && to != BoosterStageQuarantined {
		return ConflictError{Resource: "booster_stage", Reason: "expired stage cannot advance"}
	}
	b.State = to
	b.UpdatedAt = now.UTC()
	return nil
}

func (b *BoosterStage) ApplyAnomalyDisposition(decision LandingAnomalyStatus, rationale string, now time.Time) (bool, error) {
	if b.State != BoosterStageQuarantined {
		return false, nil
	}
	if decision == LandingAnomalyCleared {
		return false, nil
	}
	if decision != LandingAnomalyRejected {
		return false, FieldError{Field: "decision", Message: "must be cleared or rejected"}
	}
	b.State = BoosterStageRetired
	b.QuarantineNote = strings.TrimSpace(rationale)
	b.UpdatedAt = now.UTC()
	return true, nil
}

func (b BoosterStage) Clone() BoosterStage { return b }

func (b BoosterStage) IsUsableAt(at time.Time) bool {
	return b.ExpiresAt.After(at) && b.State != BoosterStageRetired
}
