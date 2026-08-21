package domain

import (
	"strings"
	"time"
)

type RecoveryFleetState string

const (
	RecoveryFleetStandby     RecoveryFleetState = "standby"
	RecoveryFleetAssigned    RecoveryFleetState = "assigned"
	RecoveryFleetDeployed    RecoveryFleetState = "deployed"
	RecoveryFleetMaintenance RecoveryFleetState = "maintenance"
	RecoveryFleetRetired     RecoveryFleetState = "retired"
)

type RecoveryFleet struct {
	ID                 string             `json:"id"`
	FleetCode          string             `json:"fleet_code"`
	State              RecoveryFleetState `json:"state"`
	RecoveryCapacityKg int                `json:"recovery_capacity_kg"`
	CertificationDueAt time.Time          `json:"certification_due_at"`
	LastInspectionAt   time.Time          `json:"last_inspected_at"`
	AssignedMissionID  string             `json:"assigned_mission_id,omitempty"`
	CreatedAt          time.Time          `json:"created_at"`
	UpdatedAt          time.Time          `json:"updated_at"`
	Version            int64              `json:"version"`
}

func (c RecoveryFleet) Validate() error {
	if strings.TrimSpace(c.FleetCode) == "" {
		return FieldError{Field: "fleet_code", Message: "is required"}
	}
	if c.RecoveryCapacityKg < 100 || c.RecoveryCapacityKg > 1000000 {
		return FieldError{Field: "recovery_capacity_kg", Message: "outside supported range"}
	}
	if c.CertificationDueAt.IsZero() || c.LastInspectionAt.IsZero() {
		return FieldError{Field: "recovery_fleet", Message: "certification and maintenance timestamps are required"}
	}
	switch c.State {
	case RecoveryFleetStandby, RecoveryFleetAssigned, RecoveryFleetDeployed, RecoveryFleetMaintenance, RecoveryFleetRetired:
		return nil
	default:
		return FieldError{Field: "recovery_fleet_state", Message: "is invalid"}
	}
}

func (c RecoveryFleet) EligibleFor(plannedStart time.Time, volume int) error {
	if c.State != RecoveryFleetStandby {
		return ConflictError{Resource: "recovery_fleet", Reason: "not on standby"}
	}
	if !c.IsCertifiedAt(plannedStart) {
		return ConflictError{Resource: "recovery_fleet", Reason: "certification expires before launch window opening"}
	}
	if c.RecoveryCapacityKg < volume {
		return ErrCapacityExceeded
	}
	return nil
}

func (c RecoveryFleet) IsCertifiedAt(at time.Time) bool {
	return c.CertificationDueAt.After(at) && !c.LastInspectionAt.After(at)
}

func (c RecoveryFleet) NeedsMaintenance(at time.Time) bool {
	return c.LastInspectionAt.IsZero() || c.LastInspectionAt.Before(at.Add(-72*time.Hour))
}

func (c *RecoveryFleet) StartMaintenance(now time.Time) error {
	if c.State != RecoveryFleetStandby {
		return TransitionError{Entity: "recovery_fleet", From: string(c.State), To: string(RecoveryFleetMaintenance)}
	}
	c.State = RecoveryFleetMaintenance
	c.UpdatedAt = now.UTC()
	return nil
}

func (c *RecoveryFleet) ScheduleMaintenance(now time.Time) error {
	if c.State == RecoveryFleetDeployed || c.State == RecoveryFleetRetired {
		return TransitionError{Entity: "recovery_fleet", From: string(c.State), To: string(RecoveryFleetMaintenance)}
	}
	c.State = RecoveryFleetMaintenance
	c.AssignedMissionID = ""
	c.UpdatedAt = now.UTC()
	return nil
}

func (c *RecoveryFleet) CompleteMaintenance(now time.Time) error {
	if c.State != RecoveryFleetMaintenance {
		return TransitionError{Entity: "recovery_fleet", From: string(c.State), To: string(RecoveryFleetStandby)}
	}
	c.State = RecoveryFleetStandby
	c.LastInspectionAt = now.UTC()
	c.UpdatedAt = now.UTC()
	return nil
}

func (c *RecoveryFleet) Retire(now time.Time) error {
	if c.State != RecoveryFleetStandby && c.State != RecoveryFleetMaintenance {
		return ConflictError{Resource: "recovery_fleet", Reason: "active reservation must be recovered before retirement"}
	}
	c.State = RecoveryFleetRetired
	c.AssignedMissionID = ""
	c.UpdatedAt = now.UTC()
	return nil
}
