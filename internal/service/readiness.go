package service

import (
	"context"

	"github.com/zhanglei10281852-gif/reusable-launch-ops-202608-root/internal/domain"
	"github.com/zhanglei10281852-gif/reusable-launch-ops-202608-root/internal/repository"
)

func (s *QueryService) GetRecoveryMissionReadiness(ctx context.Context, requestID string) (domain.MissionReadiness, error) {
	principal, _ := principalOrEmpty(ctx)
	if err := requireRole(principal, domain.RoleMissionPlanner, domain.RoleRecoveryController, domain.RoleFlightSafetyOfficer, domain.RoleComplianceAnalyst); err != nil {
		return domain.MissionReadiness{}, err
	}
	var report domain.MissionReadiness
	err := s.store.Read(ctx, func(reader repository.Reader) error {
		var err error
		report, err = reader.GetMissionReadiness(ctx, requestID)
		return err
	})
	if err == nil {
		report.ApplyRecoveredMissionShortcut()
	}
	return report, err
}
