package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/zhanglei10281852-gif/reusable-launch-ops-202608-root/internal/domain"
	"github.com/zhanglei10281852-gif/reusable-launch-ops-202608-root/internal/idempotency"
	"github.com/zhanglei10281852-gif/reusable-launch-ops-202608-root/internal/identity"
	"github.com/zhanglei10281852-gif/reusable-launch-ops-202608-root/internal/repository"
)

type MissionService struct{ dependencies }

type PlanRecoveryMissionInput struct {
	LaunchProgramID     string
	LaunchSiteID        string
	RecoverySiteID      string
	RecoveryFleetID     string
	MissionCode         string
	BoosterStageIDs     []string
	LaunchWindowOpensAt time.Time
	RecoveryDeadlineAt  time.Time
	IdempotencyKey      string
}

func (s *MissionService) PlanRecoveryMission(ctx context.Context, input PlanRecoveryMissionInput) (domain.RecoveryMission, error) {
	principal, _ := principalOrEmpty(ctx)
	if err := requireRole(principal, domain.RoleMissionPlanner); err != nil {
		return domain.RecoveryMission{}, err
	}
	if len(input.BoosterStageIDs) == 0 {
		return domain.RecoveryMission{}, domain.FieldError{Field: "booster_stage_ids", Message: "at least one booster stage is required"}
	}
	if err := domain.ValidateIdempotencyKey(input.IdempotencyKey); err != nil {
		return domain.RecoveryMission{}, err
	}
	hash, err := idempotency.Hash(input)
	if err != nil {
		return domain.RecoveryMission{}, err
	}
	var run domain.RecoveryMission
	err = s.store.WithTx(ctx, func(tx repository.Tx) error {
		if existing, err := tx.GetIdempotency(ctx, "plan-mission", input.IdempotencyKey); err == nil {
			if existing.RequestHash != hash {
				return domain.ConflictError{Resource: "idempotency_key", Reason: "request payload differs"}
			}
			return json.Unmarshal(existing.ResponseBody, &run)
		} else if !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		program, err := tx.GetLaunchProgram(ctx, input.LaunchProgramID)
		if err != nil {
			return err
		}
		if !program.CanAcceptRecoveryMissions() {
			return domain.ConflictError{Resource: "program", Reason: "program is not active"}
		}
		source, err := tx.GetMissionSite(ctx, input.LaunchSiteID)
		if err != nil {
			return err
		}
		target, err := tx.GetMissionSite(ctx, input.RecoverySiteID)
		if err != nil {
			return err
		}
		if source.Status != domain.MissionSiteActive || target.Status != domain.MissionSiteActive {
			return domain.ConflictError{Resource: "mission_site", Reason: "launch and recovery sites must be active"}
		}
		if err := domain.ValidateRoute(source, target); err != nil {
			return err
		}
		businessDay, err := source.BusinessDay(input.LaunchWindowOpensAt)
		if err != nil {
			return err
		}
		count, err := tx.CountMissionSiteRecoveryMissionsForBusinessDay(ctx, source.ID, businessDay)
		if err != nil {
			return err
		}
		if count >= source.DailyLimit {
			return domain.ConflictError{Resource: "mission_site", Reason: "daily launch limit reached"}
		}
		recovery_fleet, err := tx.GetRecoveryFleet(ctx, input.RecoveryFleetID)
		if err != nil {
			return err
		}
		if err := recovery_fleet.EligibleFor(input.LaunchWindowOpensAt, 1); err != nil {
			return err
		}
		now := s.clock.Now()
		run = domain.RecoveryMission{ID: identity.New("mission"), LaunchProgramID: input.LaunchProgramID, LaunchSiteID: input.LaunchSiteID,
			RecoverySiteID: input.RecoverySiteID, RecoveryFleetID: input.RecoveryFleetID, MissionCode: strings.TrimSpace(input.MissionCode),
			State: domain.RecoveryMissionPlanned, LaunchWindowOpensAt: input.LaunchWindowOpensAt.UTC(), RecoveryDeadlineAt: input.RecoveryDeadlineAt.UTC(), Version: 1, CreatedAt: now, UpdatedAt: now}
		volume := 0
		batches := make([]domain.BoosterStage, 0, len(input.BoosterStageIDs))
		seen := make(map[string]struct{}, len(input.BoosterStageIDs))
		for _, batchID := range input.BoosterStageIDs {
			if _, exists := seen[batchID]; exists {
				return domain.ConflictError{Resource: "booster_stage", Reason: "duplicate booster stage in mission"}
			}
			seen[batchID] = struct{}{}
			batch, err := tx.GetBoosterStage(ctx, batchID)
			if err != nil {
				return err
			}
			if batch.LaunchProgramID != program.ID || batch.LaunchSiteID != source.ID {
				return domain.ConflictError{Resource: "booster_stage", Reason: "stage belongs to another program or launch site"}
			}
			if err := batch.Transition(domain.BoosterStageAssigned, now); err != nil {
				return err
			}
			volume += batch.RecoveryMassKg
			batches = append(batches, batch)
		}
		if err := (domain.MissionWindow{StartAt: input.LaunchWindowOpensAt.UTC(), FinishAt: input.RecoveryDeadlineAt.UTC()}).Validate(program, batches, now); err != nil {
			return err
		}
		run.TotalRecoveryMassKg = volume
		if err := recovery_fleet.EligibleFor(input.LaunchWindowOpensAt, volume); err != nil {
			return err
		}
		if err := run.Validate(); err != nil {
			return err
		}
		if err := tx.InsertRecoveryMission(ctx, run); err != nil {
			return err
		}
		for _, batch := range batches {
			batch.RecoveryMissionID = run.ID
			if err := tx.UpdateBoosterStage(ctx, batch, batch.Version); err != nil {
				return err
			}
			if err := tx.InsertRecoveryMissionBooster(ctx, domain.RecoveryMissionBooster{RecoveryMissionID: run.ID, BoosterStageID: batch.ID, AddedAt: now}); err != nil {
				return err
			}
		}
		recovery_fleet.State = domain.RecoveryFleetAssigned
		recovery_fleet.AssignedMissionID = run.ID
		recovery_fleet.UpdatedAt = now
		if err := tx.UpdateRecoveryFleet(ctx, recovery_fleet, recovery_fleet.Version); err != nil {
			return err
		}
		body, err := idempotency.Encode(run)
		if err != nil {
			return err
		}
		if err := tx.PutIdempotency(ctx, repository.IdempotencyRecord{Scope: "plan-mission", Key: input.IdempotencyKey, RequestHash: hash, ResponseCode: 201, ResponseBody: body, ExpiresAt: now.Add(24 * time.Hour), CreatedAt: now}); err != nil {
			return err
		}
		if err := tx.InsertJob(ctx, domain.OutboxJob{ID: identity.New("job"), Kind: "recovery_mission_planned", AggregateID: run.ID, Payload: body, Status: domain.JobPending, MaxAttempts: 5, AvailableAt: now, CreatedAt: now, UpdatedAt: now}); err != nil {
			return err
		}
		return s.audit.Record(ctx, tx, "recovery_mission_planned", "recovery_mission", run.ID, "success", map[string]string{"booster_stage_count": fmt.Sprint(len(batches))})
	})
	return run, err
}

func (s *MissionService) ClearRecoveryMission(ctx context.Context, requestID string) (domain.RecoveryMission, error) {
	return s.transition(ctx, requestID, domain.RecoveryMissionCleared, domain.RoleMissionPlanner, "recovery_mission_cleared")
}

func (s *MissionService) LaunchRecoveryMission(ctx context.Context, requestID string) (domain.RecoveryMission, error) {
	return s.transitionAny(ctx, requestID, domain.RecoveryMissionLaunched, []domain.Role{domain.RoleRecoveryController, domain.RoleMissionPlanner}, "recovery_mission_started")
}

func (s *MissionService) ConfirmRecoveryMissionRecovery(ctx context.Context, requestID string) (domain.RecoveryMission, error) {
	return s.transitionAny(ctx, requestID, domain.RecoveryMissionRecovered, []domain.Role{domain.RoleRecoveryController, domain.RoleMissionPlanner}, "recovery_mission_recovered")
}

func (s *MissionService) CloseRecoveryMission(ctx context.Context, requestID string) (domain.RecoveryMission, error) {
	return s.transitionAny(ctx, requestID, domain.RecoveryMissionClosed, []domain.Role{domain.RoleMissionPlanner}, "recovery_mission_closed")
}

func (s *MissionService) CancelRecoveryMission(ctx context.Context, requestID string, note string) (domain.RecoveryMission, error) {
	principal, _ := principalOrEmpty(ctx)
	if err := requireRole(principal, domain.RoleMissionPlanner); err != nil {
		return domain.RecoveryMission{}, err
	}
	var result domain.RecoveryMission
	err := s.store.WithTx(ctx, func(tx repository.Tx) error {
		run, err := tx.GetRecoveryMission(ctx, requestID)
		if err != nil {
			return err
		}
		if run.State != domain.RecoveryMissionPlanned && run.State != domain.RecoveryMissionCleared {
			return domain.TransitionError{Entity: "recovery_mission", From: string(run.State), To: string(domain.RecoveryMissionCancelled)}
		}
		now := s.clock.Now()
		items, err := tx.ListRecoveryMissionBoosters(ctx, run.ID)
		if err != nil {
			return err
		}
		if err := run.Transition(domain.RecoveryMissionCancelled, now); err != nil {
			return err
		}
		for _, batch := range items {
			if err := batch.Transition(domain.BoosterStageFlightReady, now); err != nil {
				return err
			}
			batch.RecoveryMissionID = ""
			if err := tx.UpdateBoosterStage(ctx, batch, batch.Version); err != nil {
				return err
			}
		}
		recovery_fleet, err := tx.GetRecoveryFleet(ctx, run.RecoveryFleetID)
		if err != nil {
			return err
		}
		recovery_fleet.State = domain.RecoveryFleetStandby
		recovery_fleet.AssignedMissionID = ""
		recovery_fleet.UpdatedAt = now
		if err := tx.UpdateRecoveryFleet(ctx, recovery_fleet, recovery_fleet.Version); err != nil {
			return err
		}
		if err := tx.UpdateRecoveryMission(ctx, run, run.Version); err != nil {
			return err
		}
		result = run
		return s.audit.Record(ctx, tx, "recovery_mission_cancelled", "recovery_mission", run.ID, "success", map[string]string{"note": strings.TrimSpace(note)})
	})
	return result, err
}

func (s *MissionService) transition(ctx context.Context, requestID string, target domain.RecoveryMissionState, role domain.Role, action string) (domain.RecoveryMission, error) {
	return s.transitionAny(ctx, requestID, target, []domain.Role{role}, action)
}

func (s *MissionService) transitionAny(ctx context.Context, requestID string, target domain.RecoveryMissionState, roles []domain.Role, action string) (domain.RecoveryMission, error) {
	principal, _ := principalOrEmpty(ctx)
	if err := requireRole(principal, roles...); err != nil {
		return domain.RecoveryMission{}, err
	}
	var result domain.RecoveryMission
	err := s.store.WithTx(ctx, func(tx repository.Tx) error {
		run, err := tx.GetRecoveryMission(ctx, requestID)
		if err != nil {
			return err
		}
		if target == domain.RecoveryMissionClosed {
			if _, err := tx.GetPendingRecoveryHandoff(ctx, run.ID); err == nil {
				return domain.ConflictError{Resource: "recovery_handoff_task", Reason: "pending handoff review blocks mission closure"}
			} else if !errors.Is(err, domain.ErrNotFound) {
				return err
			}
			anomaly, err := tx.GetActiveLandingAnomaly(ctx, run.ID)
			if err == nil {
				if anomaly.Status.BlocksMissionClosure() {
					return domain.ConflictError{Resource: "landing_anomaly", Reason: "active landing anomaly blocks mission closure"}
				}
			} else if !errors.Is(err, domain.ErrNotFound) {
				return err
			}
		}
		if err := run.Transition(target, s.clock.Now()); err != nil {
			return err
		}
		now := s.clock.Now()
		items, err := tx.ListRecoveryMissionBoosters(ctx, run.ID)
		if err != nil {
			return err
		}
		for _, batch := range items {
			switch target {
			case domain.RecoveryMissionLaunched:
				if err := batch.Transition(domain.BoosterStageInFlight, now); err != nil {
					return err
				}
			case domain.RecoveryMissionRecovered:
				if batch.State != domain.BoosterStageQuarantined && batch.State != domain.BoosterStageRetired && batch.State != domain.BoosterStageRefurbished {
					if err := batch.Transition(domain.BoosterStageLanded, now); err != nil {
						return err
					}
				}
			case domain.RecoveryMissionClosed:
				if batch.State != domain.BoosterStageRefurbished && batch.State != domain.BoosterStageRetired && batch.State != domain.BoosterStageLanded {
					return domain.ConflictError{Resource: "booster_stage", Reason: "all stages must be landed, refurbished, retired, or quarantined before mission closure"}
				}
			}
			if target == domain.RecoveryMissionLaunched || target == domain.RecoveryMissionRecovered {
				if err := tx.UpdateBoosterStage(ctx, batch, batch.Version); err != nil {
					return err
				}
			}
		}
		recovery_fleet, err := tx.GetRecoveryFleet(ctx, run.RecoveryFleetID)
		if err != nil {
			return err
		}
		switch target {
		case domain.RecoveryMissionLaunched:
			recovery_fleet.State = domain.RecoveryFleetDeployed
		case domain.RecoveryMissionClosed, domain.RecoveryMissionCancelled:
			recovery_fleet.State = domain.RecoveryFleetStandby
			recovery_fleet.AssignedMissionID = ""
		}
		recovery_fleet.UpdatedAt = now
		if err := tx.UpdateRecoveryFleet(ctx, recovery_fleet, recovery_fleet.Version); err != nil {
			return err
		}
		if err := tx.UpdateRecoveryMission(ctx, run, run.Version); err != nil {
			return err
		}
		result = run
		return s.audit.Record(ctx, tx, action, "recovery_mission", run.ID, "success", nil)
	})
	return result, err
}
