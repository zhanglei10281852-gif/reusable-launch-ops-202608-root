package service

import (
	"context"

	"github.com/zhanglei10281852-gif/reusable-launch-ops-202608-root/internal/domain"
	"github.com/zhanglei10281852-gif/reusable-launch-ops-202608-root/internal/repository"
)

type QueryService struct{ dependencies }

func (s *QueryService) PlatformSummary(ctx context.Context) (repository.PlatformSummary, error) {
	principal, _ := principalOrEmpty(ctx)
	if err := requireAction(principal, domain.ActionReadOperations); err != nil {
		return repository.PlatformSummary{}, err
	}
	var summary repository.PlatformSummary
	err := s.store.Read(ctx, func(reader repository.Reader) error {
		var err error
		summary, err = reader.GetPlatformSummary(ctx)
		return err
	})
	return summary, err
}

func (s *QueryService) RecoveryMission(ctx context.Context, id string) (domain.RecoveryMission, []domain.BoosterStage, error) {
	principal, _ := principalOrEmpty(ctx)
	if err := requireRole(principal, domain.RoleMissionPlanner, domain.RoleRecoveryController, domain.RoleFlightSafetyOfficer, domain.RoleComplianceAnalyst); err != nil {
		return domain.RecoveryMission{}, nil, err
	}
	var run domain.RecoveryMission
	var items []domain.BoosterStage
	err := s.store.Read(ctx, func(reader repository.Reader) error {
		var err error
		run, err = reader.GetRecoveryMission(ctx, id)
		if err != nil {
			return err
		}
		items, err = reader.ListRecoveryMissionBoosters(ctx, id)
		return err
	})
	return run, items, err
}

func (s *QueryService) RecoveryMissions(ctx context.Context, filter repository.RecoveryMissionFilter) (repository.RecoveryMissionPage, error) {
	principal, _ := principalOrEmpty(ctx)
	if err := requireRole(principal, domain.RoleMissionPlanner, domain.RoleRecoveryController, domain.RoleFlightSafetyOfficer, domain.RoleComplianceAnalyst); err != nil {
		return repository.RecoveryMissionPage{}, err
	}
	var page repository.RecoveryMissionPage
	err := s.store.Read(ctx, func(reader repository.Reader) error {
		var err error
		page, err = reader.ListRecoveryMissions(ctx, filter)
		return err
	})
	return page, err
}

func (s *QueryService) BoosterStages(ctx context.Context, filter repository.BoosterStageFilter) (repository.BoosterStagePage, error) {
	principal, _ := principalOrEmpty(ctx)
	if err := requireRole(principal, domain.RoleMissionPlanner, domain.RoleRecoveryController, domain.RoleFlightSafetyOfficer, domain.RoleComplianceAnalyst); err != nil {
		return repository.BoosterStagePage{}, err
	}
	var page repository.BoosterStagePage
	err := s.store.Read(ctx, func(reader repository.Reader) error {
		var err error
		page, err = reader.ListBoosterStages(ctx, filter)
		return err
	})
	return page, err
}

func (s *QueryService) LandingAnomalies(ctx context.Context, filter repository.LandingAnomalyFilter) (repository.LandingAnomalyPage, error) {
	principal, _ := principalOrEmpty(ctx)
	if err := requireRole(principal, domain.RoleMissionPlanner, domain.RoleFlightSafetyOfficer, domain.RoleComplianceAnalyst); err != nil {
		return repository.LandingAnomalyPage{}, err
	}
	var page repository.LandingAnomalyPage
	err := s.store.Read(ctx, func(reader repository.Reader) error {
		var err error
		page, err = reader.ListLandingAnomalies(ctx, filter)
		return err
	})
	return page, err
}

func (s *QueryService) Audit(ctx context.Context, filter repository.AuditFilter) (repository.AuditPage, error) {
	principal, _ := principalOrEmpty(ctx)
	if err := requireRole(principal, domain.RoleComplianceAnalyst, domain.RoleMissionPlanner); err != nil {
		return repository.AuditPage{}, err
	}
	var page repository.AuditPage
	err := s.store.Read(ctx, func(reader repository.Reader) error {
		var err error
		page, err = reader.ListAuditEvents(ctx, filter)
		return err
	})
	return page, err
}
