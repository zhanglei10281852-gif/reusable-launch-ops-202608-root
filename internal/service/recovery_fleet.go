package service

import (
	"context"
	"strings"

	"github.com/zhanglei10281852-gif/reusable-launch-ops-202608-root/internal/domain"
	"github.com/zhanglei10281852-gif/reusable-launch-ops-202608-root/internal/repository"
)

type RecoveryFleetService struct{ dependencies }

func (s *RecoveryFleetService) StartMaintenance(ctx context.Context, recovery_fleetID string) (domain.RecoveryFleet, error) {
	return s.change(ctx, recovery_fleetID, "recovery_fleet_maintenance_started", func(recovery_fleet *domain.RecoveryFleet) error {
		return recovery_fleet.ScheduleMaintenance(s.clock.Now())
	})
}

func (s *RecoveryFleetService) CompleteMaintenance(ctx context.Context, recovery_fleetID string) (domain.RecoveryFleet, error) {
	return s.change(ctx, recovery_fleetID, "recovery_fleet_maintenance_recovered", func(recovery_fleet *domain.RecoveryFleet) error {
		return recovery_fleet.CompleteMaintenance(s.clock.Now())
	})
}

func (s *RecoveryFleetService) Retire(ctx context.Context, recovery_fleetID, reason string) (domain.RecoveryFleet, error) {
	if strings.TrimSpace(reason) == "" {
		return domain.RecoveryFleet{}, domain.FieldError{Field: "reason", Message: "is required"}
	}
	return s.changeWithMetadata(ctx, recovery_fleetID, "recovery_fleet_retired", map[string]string{"reason": strings.TrimSpace(reason)}, func(recovery_fleet *domain.RecoveryFleet) error {
		return recovery_fleet.Retire(s.clock.Now())
	})
}

func (s *RecoveryFleetService) change(ctx context.Context, recovery_fleetID, action string, mutate func(*domain.RecoveryFleet) error) (domain.RecoveryFleet, error) {
	return s.changeWithMetadata(ctx, recovery_fleetID, action, nil, mutate)
}

func (s *RecoveryFleetService) changeWithMetadata(ctx context.Context, recovery_fleetID, action string, metadata map[string]string, mutate func(*domain.RecoveryFleet) error) (domain.RecoveryFleet, error) {
	principal, _ := principalOrEmpty(ctx)
	if err := requireRole(principal, domain.RoleMissionPlanner); err != nil {
		return domain.RecoveryFleet{}, err
	}
	var result domain.RecoveryFleet
	err := s.store.WithTx(ctx, func(tx repository.Tx) error {
		recovery_fleet, err := tx.GetRecoveryFleet(ctx, recovery_fleetID)
		if err != nil {
			return err
		}
		before := recovery_fleet.Version
		if err := mutate(&recovery_fleet); err != nil {
			return err
		}
		if err := tx.UpdateRecoveryFleet(ctx, recovery_fleet, before); err != nil {
			return err
		}
		result = recovery_fleet
		return s.audit.Record(ctx, tx, action, "recovery_fleet", recovery_fleet.ID, "success", metadata)
	})
	return result, err
}
