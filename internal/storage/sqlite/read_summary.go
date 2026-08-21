package sqlite

import (
	"context"
	"fmt"

	"github.com/zhanglei10281852-gif/reusable-launch-ops-202608-root/internal/repository"
)

func (q *queries) GetPlatformSummary(ctx context.Context) (repository.PlatformSummary, error) {
	var summary repository.PlatformSummary
	queries := []struct {
		name   string
		target *int
		sql    string
	}{
		{"active launch_programs", &summary.LaunchProgramsActive, `SELECT COUNT(*) FROM launch_programs WHERE status = 'active'`},
		{"flight-ready booster stages", &summary.BoosterStagesFlightReady, `SELECT COUNT(*) FROM booster_stages WHERE state = 'flight_ready'`},
		{"in_flight booster stages", &summary.BoosterStagesMaterializing, `SELECT COUNT(*) FROM booster_stages WHERE state = 'in_flight'`},
		{"quarantined booster stages", &summary.BoosterStagesQuarantined, `SELECT COUNT(*) FROM booster_stages WHERE state = 'quarantined'`},
		{"standby recovery fleets", &summary.RecoveryFleetsStandby, `SELECT COUNT(*) FROM recovery_fleets WHERE state = 'standby'`},
		{"active mission requests", &summary.RecoveryMissionsActive, `SELECT COUNT(*) FROM recovery_missions WHERE state IN ('planned', 'cleared', 'in_flight', 'recovered')`},
		{"open landing_anomalies", &summary.OpenLandingAnomalies, `SELECT COUNT(*) FROM landing_anomalies WHERE status IN ('open', 'reviewing')`},
		{"pending recovery_handoff_tasks", &summary.PendingRecoveryHandoffs, `SELECT COUNT(*) FROM recovery_handoff_tasks WHERE status = 'pending'`},
		{"failed jobs", &summary.FailedJobs, `SELECT COUNT(*) FROM outbox_jobs WHERE status IN ('failed', 'dead')`},
	}
	for _, item := range queries {
		if err := q.q.QueryRowContext(ctx, item.sql).Scan(item.target); err != nil {
			return repository.PlatformSummary{}, fmt.Errorf("count %s: %w", item.name, err)
		}
	}
	return summary, nil
}
