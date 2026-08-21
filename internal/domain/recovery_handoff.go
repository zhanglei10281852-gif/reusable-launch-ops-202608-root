package domain

import (
	"strings"
	"time"
)

type RecoveryHandoffTaskStatus string

const (
	RecoveryHandoffTaskPending  RecoveryHandoffTaskStatus = "pending"
	RecoveryHandoffTaskApproved RecoveryHandoffTaskStatus = "approved"
	RecoveryHandoffTaskDenied   RecoveryHandoffTaskStatus = "denied"
	RecoveryHandoffTaskExpired  RecoveryHandoffTaskStatus = "expired"
)

func (s RecoveryHandoffTaskStatus) IsResolved() bool {
	return s == RecoveryHandoffTaskApproved || s == RecoveryHandoffTaskDenied || s == RecoveryHandoffTaskExpired
}

func (s RecoveryHandoffTaskStatus) IsPending() bool { return s == RecoveryHandoffTaskPending }

type RecoveryHandoffTask struct {
	ID                string                    `json:"id"`
	RecoveryMissionID string                    `json:"recovery_mission_id"`
	PlannerID         string                    `json:"planner_id"`
	SafetyOfficerID   string                    `json:"safety_officer_id"`
	HandoffStation    string                    `json:"handoff_station"`
	Status            RecoveryHandoffTaskStatus `json:"status"`
	ExpiresAt         time.Time                 `json:"expires_at"`
	ResolvedAt        *time.Time                `json:"resolved_at,omitempty"`
	ResolutionNote    string                    `json:"resolution_note,omitempty"`
	CreatedAt         time.Time                 `json:"created_at"`
	UpdatedAt         time.Time                 `json:"updated_at"`
	Version           int64                     `json:"version"`
}

func (h RecoveryHandoffTask) Validate() error {
	if strings.TrimSpace(h.RecoveryMissionID) == "" || strings.TrimSpace(h.PlannerID) == "" || strings.TrimSpace(h.SafetyOfficerID) == "" {
		return FieldError{Field: "recovery_handoff_task", Message: "mission, planner and safety officer are required"}
	}
	if h.PlannerID == h.SafetyOfficerID {
		return FieldError{Field: "safety_officer_id", Message: "must differ from planner"}
	}
	if strings.TrimSpace(h.HandoffStation) == "" || h.ExpiresAt.IsZero() {
		return FieldError{Field: "recovery_handoff_task", Message: "handoff_station and expiry are required"}
	}
	switch h.Status {
	case RecoveryHandoffTaskPending, RecoveryHandoffTaskApproved, RecoveryHandoffTaskDenied, RecoveryHandoffTaskExpired:
		return nil
	default:
		return FieldError{Field: "recovery_handoff_task_status", Message: "is invalid"}
	}
}

func (h RecoveryHandoffTask) CanBeResolvedBy(principal Principal) bool {
	if principal.Can(RoleMissionPlanner) {
		return true
	}
	return principal.Can(RoleRecoveryController)
}

func (h *RecoveryHandoffTask) Resolve(status RecoveryHandoffTaskStatus, note string, now time.Time) error {
	if h.Status != RecoveryHandoffTaskPending {
		return TransitionError{Entity: "recovery_handoff_task", From: string(h.Status), To: string(status)}
	}
	if now.After(h.ExpiresAt) && status != RecoveryHandoffTaskExpired {
		return ErrExpired
	}
	if status != RecoveryHandoffTaskApproved && status != RecoveryHandoffTaskDenied && status != RecoveryHandoffTaskExpired {
		return FieldError{Field: "recovery_handoff_task_status", Message: "unsupported resolution"}
	}
	now = now.UTC()
	h.Status = status
	h.ResolutionNote = strings.TrimSpace(note)
	h.ResolvedAt = &now
	h.UpdatedAt = now
	return nil
}
