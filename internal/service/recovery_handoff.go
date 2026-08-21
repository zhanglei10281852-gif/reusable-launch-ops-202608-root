package service

import (
	"context"
	"strings"
	"time"

	"github.com/zhanglei10281852-gif/reusable-launch-ops-202608-root/internal/domain"
	"github.com/zhanglei10281852-gif/reusable-launch-ops-202608-root/internal/identity"
	"github.com/zhanglei10281852-gif/reusable-launch-ops-202608-root/internal/repository"
)

type HandoffService struct {
	dependencies
	recovery_handoff_taskTTL time.Duration
}

type CreateRecoveryHandoffTaskInput struct {
	RecoveryMissionID string
	PlannerID         string
	SafetyOfficerID   string
	HandoffStation    string
}

func (s *HandoffService) CreateRecoveryHandoffTask(ctx context.Context, input CreateRecoveryHandoffTaskInput) (domain.RecoveryHandoffTask, error) {
	principal, _ := principalOrEmpty(ctx)
	if err := requireRole(principal, domain.RoleRecoveryController, domain.RoleMissionPlanner); err != nil {
		return domain.RecoveryHandoffTask{}, err
	}
	if strings.TrimSpace(input.PlannerID) == "" {
		input.PlannerID = principal.UserID
	}
	var result domain.RecoveryHandoffTask
	err := s.store.WithTx(ctx, func(tx repository.Tx) error {
		run, err := tx.GetRecoveryMission(ctx, input.RecoveryMissionID)
		if err != nil {
			return err
		}
		if run.State != domain.RecoveryMissionLaunched && run.State != domain.RecoveryMissionRecovered {
			return domain.ConflictError{Resource: "recovery_mission", Reason: "handoff review requires a launched or recovered mission"}
		}
		if _, err := tx.GetPendingRecoveryHandoff(ctx, run.ID); err == nil {
			return domain.ConflictError{Resource: "recovery_handoff_task", Reason: "mission already has a pending handoff review"}
		} else if !isNotFound(err) {
			return err
		}
		now := s.clock.Now()
		recovery_handoff_task := domain.RecoveryHandoffTask{ID: identity.New("recovery_handoff_task"), RecoveryMissionID: run.ID, PlannerID: strings.TrimSpace(input.PlannerID), SafetyOfficerID: strings.TrimSpace(input.SafetyOfficerID), HandoffStation: strings.TrimSpace(input.HandoffStation), Status: domain.RecoveryHandoffTaskPending, ExpiresAt: now.Add(s.recovery_handoff_taskTTL), Version: 1, CreatedAt: now, UpdatedAt: now}
		if err := recovery_handoff_task.Validate(); err != nil {
			return err
		}
		if err := tx.InsertRecoveryHandoffTask(ctx, recovery_handoff_task); err != nil {
			return err
		}
		result = recovery_handoff_task
		return s.audit.Record(ctx, tx, "recovery_handoff_task_created", "recovery_handoff_task", recovery_handoff_task.ID, "success", nil)
	})
	return result, err
}

func (s *HandoffService) ResolveRecoveryHandoffTask(ctx context.Context, recovery_handoff_taskID string, accepted bool, note string) (domain.RecoveryHandoffTask, error) {
	principal, _ := principalOrEmpty(ctx)
	if err := requireRole(principal, domain.RoleRecoveryController, domain.RoleMissionPlanner); err != nil {
		return domain.RecoveryHandoffTask{}, err
	}
	var result domain.RecoveryHandoffTask
	err := s.store.WithTx(ctx, func(tx repository.Tx) error {
		recovery_handoff_task, err := tx.GetRecoveryHandoffTask(ctx, recovery_handoff_taskID)
		if err != nil {
			return err
		}
		if recovery_handoff_task.SafetyOfficerID != principal.UserID && !principal.Can(domain.RoleMissionPlanner) {
			return domain.ConflictError{Resource: "recovery_handoff_task", Reason: "only the assigned safety officer may resolve it"}
		}
		status := domain.RecoveryHandoffTaskDenied
		if accepted {
			status = domain.RecoveryHandoffTaskApproved
		}
		if err := recovery_handoff_task.Resolve(status, note, s.clock.Now()); err != nil {
			return err
		}
		if err := tx.UpdateRecoveryHandoffTask(ctx, recovery_handoff_task, recovery_handoff_task.Version); err != nil {
			return err
		}
		result = recovery_handoff_task
		return s.audit.Record(ctx, tx, "recovery_handoff_task_resolved", "recovery_handoff_task", recovery_handoff_task.ID, "success", map[string]string{"status": string(status)})
	})
	return result, err
}
