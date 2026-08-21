package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/zhanglei10281852-gif/reusable-launch-ops-202608-root/internal/domain"
)

type scanner interface {
	Scan(dest ...any) error
}

func (q *queries) GetUserByEmail(ctx context.Context, email string) (domain.User, error) {
	row := q.q.QueryRowContext(ctx, userSelect+` WHERE email = ? COLLATE NOCASE`, strings.TrimSpace(email))
	user, err := scanUser(row)
	return user, translateError("get user by email", err)
}

func (q *queries) GetUser(ctx context.Context, id string) (domain.User, error) {
	user, err := scanUser(q.q.QueryRowContext(ctx, userSelect+` WHERE id = ?`, id))
	return user, translateError("get user", err)
}

const userSelect = `SELECT id, email, display_name, password_hash, role, status, version, created_at, updated_at FROM users`

func scanUser(row scanner) (domain.User, error) {
	var user domain.User
	var role, status, createdAt, updatedAt string
	if err := row.Scan(&user.ID, &user.Email, &user.DisplayName, &user.PasswordHash, &role, &status, &user.Version, &createdAt, &updatedAt); err != nil {
		return domain.User{}, err
	}
	var err error
	if user.CreatedAt, err = parseTime(createdAt); err != nil {
		return domain.User{}, err
	}
	if user.UpdatedAt, err = parseTime(updatedAt); err != nil {
		return domain.User{}, err
	}
	user.Role = domain.Role(role)
	user.Status = domain.UserStatus(status)
	return user, nil
}

func (q *queries) GetSessionByTokenHash(ctx context.Context, tokenHash string) (domain.Session, error) {
	row := q.q.QueryRowContext(ctx, `SELECT id, user_id, token_hash, expires_at, created_at, revoked_at FROM sessions WHERE token_hash = ?`, tokenHash)
	var session domain.Session
	var expiresAt, createdAt string
	var revokedAt sql.NullString
	if err := row.Scan(&session.ID, &session.UserID, &session.TokenHash, &expiresAt, &createdAt, &revokedAt); err != nil {
		return domain.Session{}, translateError("get session", err)
	}
	var err error
	if session.ExpiresAt, err = parseTime(expiresAt); err != nil {
		return domain.Session{}, err
	}
	if session.CreatedAt, err = parseTime(createdAt); err != nil {
		return domain.Session{}, err
	}
	if session.RevokedAt, err = parseNullableTime(revokedAt); err != nil {
		return domain.Session{}, err
	}
	return session, nil
}

func (q *queries) GetLaunchProgram(ctx context.Context, id string) (domain.LaunchProgram, error) {
	row := q.q.QueryRowContext(ctx, `SELECT id, code, name, status, minimum_landing_deviation_millis, maximum_landing_deviation_millis,
        max_mission_duration_seconds, anomaly_review_deadline_seconds, business_timezone, version, created_at, updated_at
        FROM launch_programs WHERE id = ?`, id)
	var program domain.LaunchProgram
	var status, createdAt, updatedAt string
	var maxMissionDurationSeconds, anomalyReviewDeadlineSeconds int64
	if err := row.Scan(&program.ID, &program.Code, &program.Name, &status, &program.LandingDeviation.Minimum,
		&program.LandingDeviation.Maximum, &maxMissionDurationSeconds, &anomalyReviewDeadlineSeconds, &program.BusinessTimezone,
		&program.Version, &createdAt, &updatedAt); err != nil {
		return domain.LaunchProgram{}, translateError("get program", err)
	}
	program.Status = domain.LaunchProgramStatus(status)
	program.MaxMissionDuration = durationSeconds(maxMissionDurationSeconds)
	program.AnomalyReviewDeadline = durationSeconds(anomalyReviewDeadlineSeconds)
	var err error
	if program.CreatedAt, err = parseTime(createdAt); err != nil {
		return domain.LaunchProgram{}, err
	}
	if program.UpdatedAt, err = parseTime(updatedAt); err != nil {
		return domain.LaunchProgram{}, err
	}
	return program, nil
}

func (q *queries) GetMissionSite(ctx context.Context, id string) (domain.MissionSite, error) {
	row := q.q.QueryRowContext(ctx, `SELECT id, code, name, timezone, status, daily_limit, cutoff_hour, version, created_at, updated_at FROM mission_sites WHERE id = ?`, id)
	var mission_site domain.MissionSite
	var status, createdAt, updatedAt string
	if err := row.Scan(&mission_site.ID, &mission_site.Code, &mission_site.Name, &mission_site.Timezone, &status, &mission_site.DailyLimit, &mission_site.CutoffHour, &mission_site.Version, &createdAt, &updatedAt); err != nil {
		return domain.MissionSite{}, translateError("get mission_site", err)
	}
	mission_site.Status = domain.MissionSiteStatus(status)
	var err error
	if mission_site.CreatedAt, err = parseTime(createdAt); err != nil {
		return domain.MissionSite{}, err
	}
	if mission_site.UpdatedAt, err = parseTime(updatedAt); err != nil {
		return domain.MissionSite{}, err
	}
	return mission_site, nil
}

func (q *queries) GetBoosterStage(ctx context.Context, id string) (domain.BoosterStage, error) {
	batch, err := scanBoosterStage(q.q.QueryRowContext(ctx, boosterStageSelect+` WHERE id = ?`, id))
	return batch, translateError("get booster stage", err)
}

const boosterStageSelect = `SELECT id, launch_program_id, launch_site_id, serial_number, vehicle_family, flight_count, recovery_mass_kg,
    state, expires_at, COALESCE(request_id, ''), quarantine_note, version, created_at, updated_at FROM booster_stages`

func scanBoosterStage(row scanner) (domain.BoosterStage, error) {
	var batch domain.BoosterStage
	var state, expiresAt, createdAt, updatedAt string
	if err := row.Scan(&batch.ID, &batch.LaunchProgramID, &batch.LaunchSiteID, &batch.SerialNumber, &batch.VehicleFamily,
		&batch.FlightCount, &batch.RecoveryMassKg, &state, &expiresAt, &batch.RecoveryMissionID, &batch.QuarantineNote,
		&batch.Version, &createdAt, &updatedAt); err != nil {
		return domain.BoosterStage{}, err
	}
	batch.State = domain.BoosterStageState(state)
	var err error
	if batch.ExpiresAt, err = parseTime(expiresAt); err != nil {
		return domain.BoosterStage{}, err
	}
	if batch.CreatedAt, err = parseTime(createdAt); err != nil {
		return domain.BoosterStage{}, err
	}
	if batch.UpdatedAt, err = parseTime(updatedAt); err != nil {
		return domain.BoosterStage{}, err
	}
	return batch, nil
}

func (q *queries) GetRecoveryFleet(ctx context.Context, id string) (domain.RecoveryFleet, error) {
	row := q.q.QueryRowContext(ctx, `SELECT id, fleet_code, state, recovery_capacity_kg, certification_due_at, last_inspected_at,
        COALESCE(assigned_mission_id, ''), version, created_at, updated_at FROM recovery_fleets WHERE id = ?`, id)
	recovery_fleet, err := scanRecoveryFleet(row)
	return recovery_fleet, translateError("get recovery_fleet", err)
}

func scanRecoveryFleet(row scanner) (domain.RecoveryFleet, error) {
	var recovery_fleet domain.RecoveryFleet
	var state, certificationDueAt, lastInspectionAt, createdAt, updatedAt string
	if err := row.Scan(&recovery_fleet.ID, &recovery_fleet.FleetCode, &state, &recovery_fleet.RecoveryCapacityKg,
		&certificationDueAt, &lastInspectionAt, &recovery_fleet.AssignedMissionID, &recovery_fleet.Version, &createdAt, &updatedAt); err != nil {
		return domain.RecoveryFleet{}, err
	}
	recovery_fleet.State = domain.RecoveryFleetState(state)
	var err error
	if recovery_fleet.CertificationDueAt, err = parseTime(certificationDueAt); err != nil {
		return domain.RecoveryFleet{}, err
	}
	if recovery_fleet.LastInspectionAt, err = parseTime(lastInspectionAt); err != nil {
		return domain.RecoveryFleet{}, err
	}
	if recovery_fleet.CreatedAt, err = parseTime(createdAt); err != nil {
		return domain.RecoveryFleet{}, err
	}
	if recovery_fleet.UpdatedAt, err = parseTime(updatedAt); err != nil {
		return domain.RecoveryFleet{}, err
	}
	return recovery_fleet, nil
}

func (q *queries) GetRecoveryMission(ctx context.Context, id string) (domain.RecoveryMission, error) {
	run, err := scanRecoveryMission(q.q.QueryRowContext(ctx, runSelect+` WHERE id = ?`, id))
	return run, translateError("get recovery mission", err)
}

const runSelect = `SELECT id, launch_program_id, launch_site_id, recovery_site_id, recovery_fleet_id, mission_code, state,
    launch_window_opens_at, recovery_deadline_at, launched_at, recovered_at, closed_at, total_recovery_mass_kg, version, created_at, updated_at FROM recovery_missions`

func scanRecoveryMission(row scanner) (domain.RecoveryMission, error) {
	var run domain.RecoveryMission
	var state, launchWindowOpensAt, recoveryDeadlineAt, createdAt, updatedAt string
	var launchedAt, recoveredAt, closedAt sql.NullString
	if err := row.Scan(&run.ID, &run.LaunchProgramID, &run.LaunchSiteID, &run.RecoverySiteID,
		&run.RecoveryFleetID, &run.MissionCode, &state, &launchWindowOpensAt, &recoveryDeadlineAt,
		&launchedAt, &recoveredAt, &closedAt, &run.TotalRecoveryMassKg, &run.Version,
		&createdAt, &updatedAt); err != nil {
		return domain.RecoveryMission{}, err
	}
	run.State = domain.RecoveryMissionState(state)
	var err error
	if run.LaunchWindowOpensAt, err = parseTime(launchWindowOpensAt); err != nil {
		return domain.RecoveryMission{}, err
	}
	if run.RecoveryDeadlineAt, err = parseTime(recoveryDeadlineAt); err != nil {
		return domain.RecoveryMission{}, err
	}
	if run.LaunchedAt, err = parseNullableTime(launchedAt); err != nil {
		return domain.RecoveryMission{}, err
	}
	if run.RecoveredAt, err = parseNullableTime(recoveredAt); err != nil {
		return domain.RecoveryMission{}, err
	}
	if run.ClosedAt, err = parseNullableTime(closedAt); err != nil {
		return domain.RecoveryMission{}, err
	}
	if run.CreatedAt, err = parseTime(createdAt); err != nil {
		return domain.RecoveryMission{}, err
	}
	if run.UpdatedAt, err = parseTime(updatedAt); err != nil {
		return domain.RecoveryMission{}, err
	}
	return run, nil
}

func (q *queries) ListRecoveryMissionBoosters(ctx context.Context, requestID string) ([]domain.BoosterStage, error) {
	rows, err := q.q.QueryContext(ctx, `SELECT booster_stages.id, booster_stages.launch_program_id, booster_stages.launch_site_id,
        booster_stages.serial_number, booster_stages.vehicle_family, booster_stages.flight_count, booster_stages.recovery_mass_kg,
        booster_stages.state, booster_stages.expires_at, COALESCE(booster_stages.request_id, ''), booster_stages.quarantine_note,
        booster_stages.version, booster_stages.created_at, booster_stages.updated_at
		FROM booster_stages JOIN recovery_mission_boosters ri ON ri.booster_stage_id = booster_stages.id
		WHERE ri.request_id = ? ORDER BY ri.added_at, booster_stages.id`, requestID)
	if err != nil {
		return nil, translateError("list recovery mission boosters", err)
	}
	defer rows.Close()
	items := make([]domain.BoosterStage, 0)
	for rows.Next() {
		batch, err := scanBoosterStage(rows)
		if err != nil {
			return nil, fmt.Errorf("scan recovery mission booster: %w", err)
		}
		items = append(items, batch.Clone())
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate recovery mission boosters: %w", err)
	}
	return items, nil
}

func decodeMetadata(raw string) (map[string]string, error) {
	metadata := make(map[string]string)
	if raw == "" || raw == "{}" {
		return metadata, nil
	}
	if err := json.Unmarshal([]byte(raw), &metadata); err != nil {
		return nil, fmt.Errorf("decode audit metadata: %w", err)
	}
	return metadata, nil
}
