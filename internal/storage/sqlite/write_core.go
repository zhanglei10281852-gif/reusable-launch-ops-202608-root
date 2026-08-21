package sqlite

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/zhanglei10281852-gif/reusable-launch-ops-202608-root/internal/domain"
	"github.com/zhanglei10281852-gif/reusable-launch-ops-202608-root/internal/repository"
)

func (q *queries) InsertUser(ctx context.Context, user domain.User) error {
	if err := user.Validate(); err != nil {
		return err
	}
	_, err := q.q.ExecContext(ctx, `INSERT INTO users(id, email, display_name, password_hash, role, status, version, created_at, updated_at)
        VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)`, user.ID, user.Email, user.DisplayName, user.PasswordHash, user.Role,
		user.Status, user.Version, formatTime(user.CreatedAt), formatTime(user.UpdatedAt))
	return translateError("insert user", err)
}

func (q *queries) InsertSession(ctx context.Context, session domain.Session) error {
	_, err := q.q.ExecContext(ctx, `INSERT INTO sessions(id, user_id, token_hash, expires_at, created_at, revoked_at)
        VALUES(?, ?, ?, ?, ?, NULL)`, session.ID, session.UserID, session.TokenHash, formatTime(session.ExpiresAt), formatTime(session.CreatedAt))
	return translateError("insert session", err)
}

func (q *queries) RevokeSessions(ctx context.Context, revocation domain.SessionRevocation, revokedAt time.Time) error {
	query := `UPDATE sessions SET revoked_at = ? WHERE id = ? AND revoked_at IS NULL`
	key := revocation.SessionID
	if revocation.AllForUser {
		query = `UPDATE sessions SET revoked_at = ? WHERE user_id = ? AND revoked_at IS NULL`
		key = revocation.UserID
	}
	result, err := q.q.ExecContext(ctx, query, formatTime(revokedAt), key)
	if err != nil {
		return translateError("revoke session", err)
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("revoke session rows affected: %w", err)
	}
	if rows == 0 {
		return fmt.Errorf("revoke session: %w", domain.ErrNotFound)
	}
	return nil
}

func (q *queries) InsertLaunchProgram(ctx context.Context, program domain.LaunchProgram) error {
	if err := program.Validate(); err != nil {
		return err
	}
	_, err := q.q.ExecContext(ctx, `INSERT INTO launch_programs(id, code, name, status, minimum_landing_deviation_millis, maximum_landing_deviation_millis,
        max_mission_duration_seconds, anomaly_review_deadline_seconds, business_timezone, version, created_at, updated_at)
        VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, program.ID, program.Code, program.Name, program.Status,
		program.LandingDeviation.Minimum, program.LandingDeviation.Maximum, int64(program.MaxMissionDuration/time.Second),
		int64(program.AnomalyReviewDeadline/time.Second), program.BusinessTimezone, program.Version,
		formatTime(program.CreatedAt), formatTime(program.UpdatedAt))
	return translateError("insert program", err)
}

func (q *queries) UpdateLaunchProgram(ctx context.Context, program domain.LaunchProgram, expectedVersion int64) error {
	if err := program.Validate(); err != nil {
		return err
	}
	result, err := q.q.ExecContext(ctx, `UPDATE launch_programs SET status = ?, version = version + 1, updated_at = ? WHERE id = ? AND version = ?`, program.Status, formatTime(program.UpdatedAt), program.ID, expectedVersion)
	if err != nil {
		return translateError("update program", err)
	}
	return expectVersion(result, "update program")
}

func (q *queries) InsertMissionSite(ctx context.Context, mission_site domain.MissionSite) error {
	if err := mission_site.Validate(); err != nil {
		return err
	}
	_, err := q.q.ExecContext(ctx, `INSERT INTO mission_sites(id, code, name, timezone, status, daily_limit, cutoff_hour, version, created_at, updated_at)
        VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, mission_site.ID, mission_site.Code, mission_site.Name, mission_site.Timezone, mission_site.Status,
		mission_site.DailyLimit, mission_site.CutoffHour, mission_site.Version, formatTime(mission_site.CreatedAt), formatTime(mission_site.UpdatedAt))
	return translateError("insert mission_site", err)
}

func (q *queries) InsertBoosterStage(ctx context.Context, batch domain.BoosterStage) error {
	if err := batch.Validate(); err != nil {
		return err
	}
	requestID := nullableString(batch.RecoveryMissionID)
	_, err := q.q.ExecContext(ctx, `INSERT INTO booster_stages(id, launch_program_id, launch_site_id, serial_number, vehicle_family,
        flight_count, recovery_mass_kg, state, expires_at, request_id, quarantine_note, version, created_at, updated_at)
        VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, batch.ID, batch.LaunchProgramID, batch.LaunchSiteID,
		batch.SerialNumber, batch.VehicleFamily, batch.FlightCount, batch.RecoveryMassKg, batch.State,
		formatTime(batch.ExpiresAt), requestID, batch.QuarantineNote, batch.Version,
		formatTime(batch.CreatedAt), formatTime(batch.UpdatedAt))
	return translateError("insert booster stage", err)
}

func (q *queries) UpdateBoosterStage(ctx context.Context, batch domain.BoosterStage, expectedVersion int64) error {
	if err := batch.Validate(); err != nil {
		return err
	}
	result, err := q.q.ExecContext(ctx, `UPDATE booster_stages SET state = ?, request_id = ?, quarantine_note = ?,
        expires_at = ?, version = version + 1, updated_at = ? WHERE id = ? AND version = ?`, batch.State,
		nullableString(batch.RecoveryMissionID), batch.QuarantineNote, formatTime(batch.ExpiresAt), formatTime(batch.UpdatedAt),
		batch.ID, expectedVersion)
	if err != nil {
		return translateError("update booster stage", err)
	}
	return expectVersion(result, "update booster stage")
}

func (q *queries) InsertRecoveryFleet(ctx context.Context, recovery_fleet domain.RecoveryFleet) error {
	if err := recovery_fleet.Validate(); err != nil {
		return err
	}
	_, err := q.q.ExecContext(ctx, `INSERT INTO recovery_fleets(id, fleet_code, state, recovery_capacity_kg, certification_due_at,
        last_inspected_at, assigned_mission_id, version, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		recovery_fleet.ID, recovery_fleet.FleetCode, recovery_fleet.State, recovery_fleet.RecoveryCapacityKg,
		formatTime(recovery_fleet.CertificationDueAt), formatTime(recovery_fleet.LastInspectionAt), nullableString(recovery_fleet.AssignedMissionID),
		recovery_fleet.Version, formatTime(recovery_fleet.CreatedAt), formatTime(recovery_fleet.UpdatedAt))
	return translateError("insert recovery_fleet", err)
}

func (q *queries) UpdateRecoveryFleet(ctx context.Context, recovery_fleet domain.RecoveryFleet, expectedVersion int64) error {
	if err := recovery_fleet.Validate(); err != nil {
		return err
	}
	result, err := q.q.ExecContext(ctx, `UPDATE recovery_fleets SET state = ?, recovery_capacity_kg = ?, certification_due_at = ?,
        last_inspected_at = ?, assigned_mission_id = ?, version = version + 1, updated_at = ? WHERE id = ? AND version = ?`,
		recovery_fleet.State, recovery_fleet.RecoveryCapacityKg, formatTime(recovery_fleet.CertificationDueAt), formatTime(recovery_fleet.LastInspectionAt),
		nullableString(recovery_fleet.AssignedMissionID), formatTime(recovery_fleet.UpdatedAt), recovery_fleet.ID, expectedVersion)
	if err != nil {
		return translateError("update recovery_fleet", err)
	}
	return expectVersion(result, "update recovery_fleet")
}

func (q *queries) InsertRecoveryMission(ctx context.Context, run domain.RecoveryMission) error {
	if err := run.Validate(); err != nil {
		return err
	}
	_, err := q.q.ExecContext(ctx, `INSERT INTO recovery_missions(id, launch_program_id, launch_site_id, recovery_site_id, recovery_fleet_id,
        mission_code, state, launch_window_opens_at, recovery_deadline_at, launched_at, recovered_at, closed_at,
        total_recovery_mass_kg, version, created_at, updated_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		run.ID, run.LaunchProgramID, run.LaunchSiteID, run.RecoverySiteID, run.RecoveryFleetID,
		run.MissionCode, run.State, formatTime(run.LaunchWindowOpensAt), formatTime(run.RecoveryDeadlineAt),
		nullableTime(run.LaunchedAt), nullableTime(run.RecoveredAt), nullableTime(run.ClosedAt),
		run.TotalRecoveryMassKg, run.Version, formatTime(run.CreatedAt), formatTime(run.UpdatedAt))
	return translateError("insert recovery mission", err)
}

func (q *queries) UpdateRecoveryMission(ctx context.Context, run domain.RecoveryMission, expectedVersion int64) error {
	if err := run.Validate(); err != nil {
		return err
	}
	result, err := q.q.ExecContext(ctx, `UPDATE recovery_missions SET state = ?, launched_at = ?, recovered_at = ?, closed_at = ?,
        version = version + 1, updated_at = ? WHERE id = ? AND version = ?`, run.State,
		nullableTime(run.LaunchedAt), nullableTime(run.RecoveredAt), nullableTime(run.ClosedAt),
		formatTime(run.UpdatedAt), run.ID, expectedVersion)
	if err != nil {
		return translateError("update recovery mission", err)
	}
	return expectVersion(result, "update recovery mission")
}

func (q *queries) InsertRecoveryMissionBooster(ctx context.Context, item domain.RecoveryMissionBooster) error {
	_, err := q.q.ExecContext(ctx, `INSERT INTO recovery_mission_boosters(request_id, booster_stage_id, added_at) VALUES(?, ?, ?)`,
		item.RecoveryMissionID, item.BoosterStageID, formatTime(item.AddedAt))
	return translateError("insert recovery mission booster", err)
}

func (q *queries) InsertRecoveryHandoffTask(ctx context.Context, recovery_handoff_task domain.RecoveryHandoffTask) error {
	if err := recovery_handoff_task.Validate(); err != nil {
		return err
	}
	_, err := q.q.ExecContext(ctx, `INSERT INTO recovery_handoff_tasks(id, request_id, planner_id, safety_officer_id,
        handoff_station, status, expires_at, resolved_at, resolution_note, version, created_at, updated_at)
        VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, recovery_handoff_task.ID, recovery_handoff_task.RecoveryMissionID, recovery_handoff_task.PlannerID,
		recovery_handoff_task.SafetyOfficerID, recovery_handoff_task.HandoffStation, recovery_handoff_task.Status, formatTime(recovery_handoff_task.ExpiresAt), nullableTime(recovery_handoff_task.ResolvedAt),
		recovery_handoff_task.ResolutionNote, recovery_handoff_task.Version, formatTime(recovery_handoff_task.CreatedAt), formatTime(recovery_handoff_task.UpdatedAt))
	return translateError("insert recovery_handoff_task", err)
}

func (q *queries) UpdateRecoveryHandoffTask(ctx context.Context, recovery_handoff_task domain.RecoveryHandoffTask, expectedVersion int64) error {
	if err := recovery_handoff_task.Validate(); err != nil {
		return err
	}
	result, err := q.q.ExecContext(ctx, `UPDATE recovery_handoff_tasks SET status = ?, resolved_at = ?, resolution_note = ?,
        version = version + 1, updated_at = ? WHERE id = ? AND version = ?`, recovery_handoff_task.Status,
		nullableTime(recovery_handoff_task.ResolvedAt), recovery_handoff_task.ResolutionNote, formatTime(recovery_handoff_task.UpdatedAt), recovery_handoff_task.ID, expectedVersion)
	if err != nil {
		return translateError("update recovery_handoff_task", err)
	}
	return expectVersion(result, "update recovery_handoff_task")
}

func (q *queries) InsertTelemetrySample(ctx context.Context, sample domain.TelemetrySample) error {
	if err := sample.Validate(); err != nil {
		return err
	}
	_, err := q.q.ExecContext(ctx, `INSERT INTO telemetry_samples(id, request_id, telemetry_channel, sequence,
        landing_deviation_millis, recorded_at, received_at) VALUES(?, ?, ?, ?, ?, ?, ?)`, sample.ID,
		sample.RecoveryMissionID, sample.TelemetryChannel, sample.Sequence, sample.LandingDeviation,
		formatTime(sample.RecordedAt), formatTime(sample.ReceivedAt))
	return translateError("insert landing_deviation sample", err)
}

func (q *queries) InsertLandingAnomaly(ctx context.Context, landing_anomaly domain.LandingAnomaly) error {
	_, err := q.q.ExecContext(ctx, `INSERT INTO landing_anomalies(id, request_id, status, first_sample_at, last_sample_at,
        minimum_landing_deviation_millis, maximum_landing_deviation_millis, sample_count, review_due_at, version, created_at, updated_at)
        VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, landing_anomaly.ID, landing_anomaly.RecoveryMissionID, landing_anomaly.Status,
		formatTime(landing_anomaly.FirstSampleAt), formatTime(landing_anomaly.LastSampleAt), landing_anomaly.Minimum, landing_anomaly.Maximum,
		landing_anomaly.SampleCount, formatTime(landing_anomaly.ReviewDueAt), landing_anomaly.Version,
		formatTime(landing_anomaly.CreatedAt), formatTime(landing_anomaly.UpdatedAt))
	return translateError("insert landing_anomaly", err)
}

func (q *queries) UpdateLandingAnomaly(ctx context.Context, landing_anomaly domain.LandingAnomaly, expectedVersion int64) error {
	result, err := q.q.ExecContext(ctx, `UPDATE landing_anomalies SET status = ?, first_sample_at = ?, last_sample_at = ?,
        minimum_landing_deviation_millis = ?, maximum_landing_deviation_millis = ?, sample_count = ?, review_due_at = ?,
        version = version + 1, updated_at = ? WHERE id = ? AND version = ?`, landing_anomaly.Status,
		formatTime(landing_anomaly.FirstSampleAt), formatTime(landing_anomaly.LastSampleAt), landing_anomaly.Minimum, landing_anomaly.Maximum,
		landing_anomaly.SampleCount, formatTime(landing_anomaly.ReviewDueAt), formatTime(landing_anomaly.UpdatedAt), landing_anomaly.ID, expectedVersion)
	if err != nil {
		return translateError("update landing_anomaly", err)
	}
	return expectVersion(result, "update landing_anomaly")
}

func (q *queries) InsertAnomalyDisposition(ctx context.Context, decision domain.AnomalyDisposition) error {
	_, err := q.q.ExecContext(ctx, `INSERT INTO anomaly_dispositions(id, landing_anomaly_id, flight_safety_officer, decision, rationale, created_at)
        VALUES(?, ?, ?, ?, ?, ?)`, decision.ID, decision.LandingAnomalyID, decision.Reviewer, decision.Decision,
		decision.Rationale, formatTime(decision.CreatedAt))
	return translateError("insert review decision", err)
}

func (q *queries) InsertAuditEvent(ctx context.Context, event domain.AuditEvent) error {
	metadata, err := json.Marshal(event.Metadata)
	if err != nil {
		return fmt.Errorf("encode audit metadata: %w", err)
	}
	_, err = q.q.ExecContext(ctx, `INSERT INTO audit_events(id, request_id, actor, action, entity_type, entity_id,
        outcome, metadata_json, created_at) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)`, event.ID, event.RequestID,
		event.Actor, event.Action, event.EntityType, event.EntityID, event.Outcome, string(metadata), formatTime(event.CreatedAt))
	return translateError("insert audit event", err)
}

func (q *queries) PutIdempotency(ctx context.Context, record repository.IdempotencyRecord) error {
	_, err := q.q.ExecContext(ctx, `INSERT INTO idempotency_records(scope, idempotency_key, request_hash,
        response_code, response_body, expires_at, created_at) VALUES(?, ?, ?, ?, ?, ?, ?)`, record.Scope,
		record.Key, record.RequestHash, record.ResponseCode, append([]byte(nil), record.ResponseBody...),
		formatTime(record.ExpiresAt), formatTime(record.CreatedAt))
	return translateError("put idempotency record", err)
}

func nullableString(value string) any {
	if value == "" {
		return nil
	}
	return value
}

func nullableTime(value *time.Time) any {
	if value == nil {
		return nil
	}
	return formatTime(*value)
}
