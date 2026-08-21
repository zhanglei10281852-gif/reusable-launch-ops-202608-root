package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/zhanglei10281852-gif/reusable-launch-ops-202608-root/internal/domain"
)

func (q *queries) GetMissionReadiness(ctx context.Context, requestID string) (domain.MissionReadiness, error) {
	run, err := q.GetRecoveryMission(ctx, requestID)
	if err != nil {
		return domain.MissionReadiness{}, err
	}
	var report domain.MissionReadiness
	report.RecoveryMissionID = run.ID
	report.RecoveryMissionState = run.State
	if err := q.q.QueryRowContext(ctx, `SELECT COUNT(*) FROM recovery_mission_boosters WHERE request_id = ?`, requestID).Scan(&report.ExpectedBoosterStageCount); err != nil {
		return domain.MissionReadiness{}, translateError("count mission booster stages", err)
	}
	if err := q.q.QueryRowContext(ctx, `SELECT COUNT(*) FROM recovery_mission_boosters ri JOIN booster_stages s ON s.id = ri.booster_stage_id
        WHERE ri.request_id = ? AND s.state IN ('landed', 'refurbished', 'retired', 'quarantined')`, requestID).Scan(&report.RecoveredBoosterStageCount); err != nil {
		return domain.MissionReadiness{}, translateError("count recovered booster stages", err)
	}
	if err := q.q.QueryRowContext(ctx, `SELECT COUNT(*) FROM recovery_mission_boosters ri JOIN booster_stages s ON s.id = ri.booster_stage_id
		WHERE ri.request_id = ? AND s.state = 'refurbished'`, requestID).Scan(&report.RefurbishedBoosterStageCount); err != nil {
		return domain.MissionReadiness{}, translateError("count refurbished booster stages", err)
	}
	if err := q.q.QueryRowContext(ctx, `SELECT COUNT(*) FROM recovery_mission_boosters ri JOIN booster_stages s ON s.id = ri.booster_stage_id
		WHERE ri.request_id = ? AND s.state = 'retired'`, requestID).Scan(&report.RetiredBoosterStageCount); err != nil {
		return domain.MissionReadiness{}, translateError("count retired booster stages", err)
	}
	if err := q.q.QueryRowContext(ctx, `SELECT COUNT(*) FROM recovery_mission_boosters ri JOIN booster_stages s ON s.id = ri.booster_stage_id
		WHERE ri.request_id = ? AND s.state = 'quarantined'`, requestID).Scan(&report.QuarantinedCount); err != nil {
		return domain.MissionReadiness{}, translateError("count quarantined booster stages", err)
	}
	var pending int
	if err := q.q.QueryRowContext(ctx, `SELECT COUNT(*) FROM recovery_handoff_tasks WHERE request_id = ? AND status = 'pending'`, requestID).Scan(&pending); err != nil {
		return domain.MissionReadiness{}, translateError("count pending recovery_handoff_tasks", err)
	}
	report.PendingRecoveryHandoff = pending > 0
	var open int
	if err := q.q.QueryRowContext(ctx, `SELECT COUNT(*) FROM landing_anomalies WHERE request_id = ? AND status IN ('open', 'reviewing')`, requestID).Scan(&open); err != nil {
		return domain.MissionReadiness{}, translateError("count open landing_anomalies", err)
	}
	report.OpenLandingAnomaly = open > 0
	var lastSample sql.NullString
	if err := q.q.QueryRowContext(ctx, `SELECT MAX(recorded_at) FROM telemetry_samples WHERE request_id = ?`, requestID).Scan(&lastSample); err != nil {
		return domain.MissionReadiness{}, translateError("get last sample", err)
	}
	if lastSample.Valid {
		parsed, err := parseTime(lastSample.String)
		if err != nil {
			return domain.MissionReadiness{}, err
		}
		report.LastSampleAt = &parsed
	}
	report.Evaluate()
	return report.Clone(), nil
}

func (q *queries) latestSampleAt(ctx context.Context, requestID string) (time.Time, error) {
	var raw string
	if err := q.q.QueryRowContext(ctx, `SELECT recorded_at FROM telemetry_samples WHERE request_id = ? ORDER BY recorded_at DESC LIMIT 1`, requestID).Scan(&raw); err != nil {
		return time.Time{}, translateError("get latest sample", err)
	}
	parsed, err := parseTime(raw)
	if err != nil {
		return time.Time{}, fmt.Errorf("parse latest sample: %w", err)
	}
	return parsed, nil
}
