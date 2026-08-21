package service

import (
	"context"

	"github.com/zhanglei10281852-gif/reusable-launch-ops-202608-root/internal/domain"
	"github.com/zhanglei10281852-gif/reusable-launch-ops-202608-root/internal/identity"
	"github.com/zhanglei10281852-gif/reusable-launch-ops-202608-root/internal/repository"
	"github.com/zhanglei10281852-gif/reusable-launch-ops-202608-root/internal/requestmeta"
)

type CatalogService struct{ dependencies }

func (s *CatalogService) CreateLaunchProgram(ctx context.Context, program domain.LaunchProgram) (domain.LaunchProgram, error) {
	principal, _ := principalOrEmpty(ctx)
	if err := requireRole(principal, domain.RoleMissionPlanner); err != nil {
		return domain.LaunchProgram{}, err
	}
	now := s.clock.Now()
	program.ID = identity.New("program")
	program.Code = domain.NormalizeCode(program.Code)
	if err := domain.ValidateBusinessCode("code", program.Code); err != nil {
		return domain.LaunchProgram{}, err
	}
	program.Status = domain.LaunchProgramDraft
	program.Version = 1
	program.CreatedAt, program.UpdatedAt = now, now
	err := s.store.WithTx(ctx, func(tx repository.Tx) error {
		if err := tx.InsertLaunchProgram(ctx, program); err != nil {
			return err
		}
		return s.audit.Record(ctx, tx, "launch_program_created", "launch_program", program.ID, "success", nil)
	})
	return program, err
}

func (s *CatalogService) ActivateLaunchProgram(ctx context.Context, launchProgramID string) (domain.LaunchProgram, error) {
	principal, _ := principalOrEmpty(ctx)
	if err := requireRole(principal, domain.RoleMissionPlanner); err != nil {
		return domain.LaunchProgram{}, err
	}
	var result domain.LaunchProgram
	err := s.store.WithTx(ctx, func(tx repository.Tx) error {
		program, err := tx.GetLaunchProgram(ctx, launchProgramID)
		if err != nil {
			return err
		}
		if program.Status != domain.LaunchProgramDraft {
			return domain.TransitionError{Entity: "program", From: string(program.Status), To: string(domain.LaunchProgramActive)}
		}
		before := program.Version
		program.Status = domain.LaunchProgramActive
		program.UpdatedAt = s.clock.Now()
		if err := tx.UpdateLaunchProgram(ctx, program, before); err != nil {
			return err
		}
		result = program
		return s.audit.Record(ctx, tx, "launch_program_activated", "launch_program", program.ID, "success", nil)
	})
	return result, err
}

func (s *CatalogService) CreateMissionSite(ctx context.Context, mission_site domain.MissionSite) (domain.MissionSite, error) {
	principal, _ := principalOrEmpty(ctx)
	if err := requireRole(principal, domain.RoleMissionPlanner); err != nil {
		return domain.MissionSite{}, err
	}
	now := s.clock.Now()
	mission_site.ID = identity.New("mission_site")
	mission_site.Code = domain.NormalizeCode(mission_site.Code)
	if err := domain.ValidateBusinessCode("code", mission_site.Code); err != nil {
		return domain.MissionSite{}, err
	}
	mission_site.Status = domain.MissionSiteActive
	mission_site.Version = 1
	mission_site.CreatedAt, mission_site.UpdatedAt = now, now
	err := s.store.WithTx(ctx, func(tx repository.Tx) error {
		if err := tx.InsertMissionSite(ctx, mission_site); err != nil {
			return err
		}
		return s.audit.Record(ctx, tx, "mission_site_created", "mission_site", mission_site.ID, "success", nil)
	})
	return mission_site, err
}

func (s *CatalogService) CreateRecoveryFleet(ctx context.Context, recovery_fleet domain.RecoveryFleet) (domain.RecoveryFleet, error) {
	principal, _ := principalOrEmpty(ctx)
	if err := requireRole(principal, domain.RoleMissionPlanner); err != nil {
		return domain.RecoveryFleet{}, err
	}
	now := s.clock.Now()
	recovery_fleet.ID = identity.New("fleet")
	recovery_fleet.FleetCode = domain.NormalizeCode(recovery_fleet.FleetCode)
	if err := domain.ValidateBusinessCode("fleet_code", recovery_fleet.FleetCode); err != nil {
		return domain.RecoveryFleet{}, err
	}
	recovery_fleet.State = domain.RecoveryFleetStandby
	recovery_fleet.Version = 1
	recovery_fleet.CreatedAt, recovery_fleet.UpdatedAt = now, now
	err := s.store.WithTx(ctx, func(tx repository.Tx) error {
		if err := tx.InsertRecoveryFleet(ctx, recovery_fleet); err != nil {
			return err
		}
		return s.audit.Record(ctx, tx, "recovery_fleet_created", "recovery_fleet", recovery_fleet.ID, "success", nil)
	})
	return recovery_fleet, err
}

func (s *CatalogService) RegisterBoosterStage(ctx context.Context, batch domain.BoosterStage) (domain.BoosterStage, error) {
	principal, _ := principalOrEmpty(ctx)
	if err := requireRole(principal, domain.RoleMissionPlanner); err != nil {
		return domain.BoosterStage{}, err
	}
	now := s.clock.Now()
	batch.ID = identity.New("stage")
	batch.State = domain.BoosterStageHangared
	batch.Version = 1
	batch.CreatedAt, batch.UpdatedAt = now, now
	err := s.store.WithTx(ctx, func(tx repository.Tx) error {
		if err := tx.InsertBoosterStage(ctx, batch); err != nil {
			return err
		}
		return s.audit.Record(ctx, tx, "booster_stage_registered", "booster_stage", batch.ID, "success", nil)
	})
	return batch, err
}

func (s *CatalogService) VerifyBoosterStage(ctx context.Context, boosterStageID string) (domain.BoosterStage, error) {
	principal, _ := principalOrEmpty(ctx)
	if err := requireRole(principal, domain.RoleMissionPlanner); err != nil {
		return domain.BoosterStage{}, err
	}
	var result domain.BoosterStage
	txCtx := transactionContext(ctx)
	err := s.store.WithTx(txCtx, func(tx repository.Tx) error {
		batch, err := tx.GetBoosterStage(txCtx, boosterStageID)
		if err != nil {
			return err
		}
		if err := batch.Transition(domain.BoosterStageFlightReady, s.clock.Now()); err != nil {
			return err
		}
		if err := tx.UpdateBoosterStage(txCtx, batch, batch.Version); err != nil {
			return err
		}
		result = batch
		return s.audit.Record(txCtx, tx, "booster_stage_verified", "booster_stage", batch.ID, "success", nil)
	})
	return result, err
}

func principalOrEmpty(ctx context.Context) (domain.Principal, bool) {
	principal, ok := requestmeta.Principal(ctx)
	return principal, ok
}
