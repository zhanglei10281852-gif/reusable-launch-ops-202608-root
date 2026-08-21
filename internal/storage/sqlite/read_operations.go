package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/zhanglei10281852-gif/reusable-launch-ops-202608-root/internal/domain"
	"github.com/zhanglei10281852-gif/reusable-launch-ops-202608-root/internal/repository"
)

func (q *queries) GetPendingRecoveryHandoff(ctx context.Context, requestID string) (domain.RecoveryHandoffTask, error) {
	recovery_handoff_task, err := scanRecoveryHandoffTask(q.q.QueryRowContext(ctx, recovery_handoff_taskSelect+` WHERE request_id = ? AND status = 'pending'`, requestID))
	return recovery_handoff_task, translateError("get pending recovery_handoff_task", err)
}

func (q *queries) GetRecoveryHandoffTask(ctx context.Context, id string) (domain.RecoveryHandoffTask, error) {
	recovery_handoff_task, err := scanRecoveryHandoffTask(q.q.QueryRowContext(ctx, recovery_handoff_taskSelect+` WHERE id = ?`, id))
	return recovery_handoff_task, translateError("get recovery_handoff_task", err)
}

const recovery_handoff_taskSelect = `SELECT id, request_id, planner_id, safety_officer_id, handoff_station, status, expires_at,
    resolved_at, resolution_note, version, created_at, updated_at FROM recovery_handoff_tasks`

func scanRecoveryHandoffTask(row scanner) (domain.RecoveryHandoffTask, error) {
	var recovery_handoff_task domain.RecoveryHandoffTask
	var status, expiresAt, createdAt, updatedAt string
	var resolvedAt sql.NullString
	if err := row.Scan(&recovery_handoff_task.ID, &recovery_handoff_task.RecoveryMissionID, &recovery_handoff_task.PlannerID, &recovery_handoff_task.SafetyOfficerID,
		&recovery_handoff_task.HandoffStation, &status, &expiresAt, &resolvedAt, &recovery_handoff_task.ResolutionNote,
		&recovery_handoff_task.Version, &createdAt, &updatedAt); err != nil {
		return domain.RecoveryHandoffTask{}, err
	}
	recovery_handoff_task.Status = domain.RecoveryHandoffTaskStatus(status)
	var err error
	if recovery_handoff_task.ExpiresAt, err = parseTime(expiresAt); err != nil {
		return domain.RecoveryHandoffTask{}, err
	}
	if recovery_handoff_task.ResolvedAt, err = parseNullableTime(resolvedAt); err != nil {
		return domain.RecoveryHandoffTask{}, err
	}
	if recovery_handoff_task.CreatedAt, err = parseTime(createdAt); err != nil {
		return domain.RecoveryHandoffTask{}, err
	}
	if recovery_handoff_task.UpdatedAt, err = parseTime(updatedAt); err != nil {
		return domain.RecoveryHandoffTask{}, err
	}
	return recovery_handoff_task, nil
}

func (q *queries) GetActiveLandingAnomaly(ctx context.Context, requestID string) (domain.LandingAnomaly, error) {
	landing_anomaly, err := scanLandingAnomaly(q.q.QueryRowContext(ctx, landing_anomalySelect+` WHERE request_id = ? AND status IN ('open', 'reviewing')`, requestID))
	return landing_anomaly, translateError("get active landing_anomaly", err)
}

func (q *queries) GetLandingAnomaly(ctx context.Context, id string) (domain.LandingAnomaly, error) {
	landing_anomaly, err := scanLandingAnomaly(q.q.QueryRowContext(ctx, landing_anomalySelect+` WHERE id = ?`, id))
	return landing_anomaly, translateError("get landing_anomaly", err)
}

const landing_anomalySelect = `SELECT id, request_id, status, first_sample_at, last_sample_at,
    minimum_landing_deviation_millis, maximum_landing_deviation_millis, sample_count, review_due_at, version, created_at, updated_at FROM landing_anomalies`

func scanLandingAnomaly(row scanner) (domain.LandingAnomaly, error) {
	var landing_anomaly domain.LandingAnomaly
	var status, firstSampleAt, lastSampleAt, reviewDueAt, createdAt, updatedAt string
	if err := row.Scan(&landing_anomaly.ID, &landing_anomaly.RecoveryMissionID, &status, &firstSampleAt, &lastSampleAt,
		&landing_anomaly.Minimum, &landing_anomaly.Maximum, &landing_anomaly.SampleCount, &reviewDueAt,
		&landing_anomaly.Version, &createdAt, &updatedAt); err != nil {
		return domain.LandingAnomaly{}, err
	}
	landing_anomaly.Status = domain.LandingAnomalyStatus(status)
	var err error
	if landing_anomaly.FirstSampleAt, err = parseTime(firstSampleAt); err != nil {
		return domain.LandingAnomaly{}, err
	}
	if landing_anomaly.LastSampleAt, err = parseTime(lastSampleAt); err != nil {
		return domain.LandingAnomaly{}, err
	}
	if landing_anomaly.ReviewDueAt, err = parseTime(reviewDueAt); err != nil {
		return domain.LandingAnomaly{}, err
	}
	if landing_anomaly.CreatedAt, err = parseTime(createdAt); err != nil {
		return domain.LandingAnomaly{}, err
	}
	if landing_anomaly.UpdatedAt, err = parseTime(updatedAt); err != nil {
		return domain.LandingAnomaly{}, err
	}
	return landing_anomaly, nil
}

func (q *queries) GetIdempotency(ctx context.Context, scope, key string) (repository.IdempotencyRecord, error) {
	row := q.q.QueryRowContext(ctx, `SELECT scope, idempotency_key, request_hash, response_code, response_body, expires_at, created_at
        FROM idempotency_records WHERE scope = ? AND idempotency_key = ?`, scope, key)
	var record repository.IdempotencyRecord
	var expiresAt, createdAt string
	if err := row.Scan(&record.Scope, &record.Key, &record.RequestHash, &record.ResponseCode, &record.ResponseBody, &expiresAt, &createdAt); err != nil {
		return repository.IdempotencyRecord{}, translateError("get idempotency record", err)
	}
	var err error
	if record.ExpiresAt, err = parseTime(expiresAt); err != nil {
		return repository.IdempotencyRecord{}, err
	}
	if record.CreatedAt, err = parseTime(createdAt); err != nil {
		return repository.IdempotencyRecord{}, err
	}
	record.ResponseBody = append([]byte(nil), record.ResponseBody...)
	return record, nil
}

func (q *queries) CountMissionSiteRecoveryMissionsForBusinessDay(ctx context.Context, mission_siteID, businessDay string) (int, error) {
	var count int
	err := q.q.QueryRowContext(ctx, `SELECT COUNT(*) FROM recovery_missions
        WHERE launch_site_id = ? AND substr(launch_window_opens_at, 1, 10) = ? AND state != 'cancelled'`, mission_siteID, businessDay).Scan(&count)
	if err != nil {
		return 0, translateError("count mission_site recovery_missions", err)
	}
	return count, nil
}

func (q *queries) ListRecoveryMissions(ctx context.Context, filter repository.RecoveryMissionFilter) (repository.RecoveryMissionPage, error) {
	page := filter.Page.Normalize(200)
	where, args := buildRecoveryMissionWhere(filter)
	countWhere, countArgs := buildRecoveryMissionWhere(filter.CountFilter())
	var total int
	if err := q.q.QueryRowContext(ctx, `SELECT COUNT(*) FROM recovery_missions`+countWhere, countArgs...).Scan(&total); err != nil {
		return repository.RecoveryMissionPage{}, translateError("count recovery_missions", err)
	}
	sortColumn := runSortColumn(page.Sort)
	direction := " ASC"
	if page.Desc {
		direction = " DESC"
	}
	query := runSelect + where + ` ORDER BY ` + sortColumn + direction + `, id ASC LIMIT ? OFFSET ?`
	rows, err := q.q.QueryContext(ctx, query, append(args, page.Limit, page.Offset)...)
	if err != nil {
		return repository.RecoveryMissionPage{}, translateError("list recovery_missions", err)
	}
	defer rows.Close()
	items := make([]domain.RecoveryMission, 0, page.Limit)
	for rows.Next() {
		run, err := scanRecoveryMission(rows)
		if err != nil {
			return repository.RecoveryMissionPage{}, fmt.Errorf("scan recovery mission: %w", err)
		}
		items = append(items, run)
	}
	if err := rows.Err(); err != nil {
		return repository.RecoveryMissionPage{}, fmt.Errorf("iterate recovery_missions: %w", err)
	}
	return repository.RecoveryMissionPage{Items: items, Total: total}, nil
}

func buildRecoveryMissionWhere(filter repository.RecoveryMissionFilter) (string, []any) {
	clauses := make([]string, 0, 6)
	args := make([]any, 0, 6)
	appendStringFilter := func(column, value string) {
		if value != "" {
			clauses = append(clauses, column+" = ?")
			args = append(args, value)
		}
	}
	appendStringFilter("launch_program_id", filter.LaunchProgramID)
	appendStringFilter("launch_site_id", filter.LaunchSiteID)
	appendStringFilter("recovery_site_id", filter.RecoverySiteID)
	appendStringFilter("state", string(filter.State))
	if filter.From != nil {
		clauses = append(clauses, "launch_window_opens_at >= ?")
		args = append(args, formatTime(*filter.From))
	}
	if filter.To != nil {
		clauses = append(clauses, "launch_window_opens_at < ?")
		args = append(args, formatTime(*filter.To))
	}
	if len(clauses) == 0 {
		return "", args
	}
	return " WHERE " + strings.Join(clauses, " AND "), args
}

func runSortColumn(value string) string {
	switch value {
	case "recovery_deadline_at":
		return "recovery_deadline_at"
	case "updated_at":
		return "updated_at"
	case "mission_code":
		return "mission_code"
	default:
		return "launch_window_opens_at"
	}
}

func (q *queries) ListBoosterStages(ctx context.Context, filter repository.BoosterStageFilter) (repository.BoosterStagePage, error) {
	page := filter.Page.Normalize(200)
	where, args := buildBoosterStageWhere(filter)
	var total int
	if err := q.q.QueryRowContext(ctx, `SELECT COUNT(*) FROM booster_stages`+where, args...).Scan(&total); err != nil {
		return repository.BoosterStagePage{}, translateError("count booster_stages", err)
	}
	query := boosterStageSelect + where + ` ORDER BY expires_at ASC, id ASC LIMIT ? OFFSET ?`
	rows, err := q.q.QueryContext(ctx, query, append(args, page.Limit, page.Offset)...)
	if err != nil {
		return repository.BoosterStagePage{}, translateError("list booster_stages", err)
	}
	defer rows.Close()
	items := make([]domain.BoosterStage, 0, page.Limit)
	for rows.Next() {
		batch, err := scanBoosterStage(rows)
		if err != nil {
			return repository.BoosterStagePage{}, fmt.Errorf("scan booster stage: %w", err)
		}
		items = append(items, batch.Clone())
	}
	if err := rows.Err(); err != nil {
		return repository.BoosterStagePage{}, fmt.Errorf("iterate booster_stages: %w", err)
	}
	return repository.BoosterStagePage{Items: items, Total: total}, nil
}

func buildBoosterStageWhere(filter repository.BoosterStageFilter) (string, []any) {
	clauses := make([]string, 0, 5)
	args := make([]any, 0, 5)
	values := []struct{ column, value string }{
		{"launch_program_id", filter.LaunchProgramID}, {"launch_site_id", filter.MissionSiteID}, {"request_id", filter.RecoveryMissionID}, {"state", string(filter.State)},
	}
	for _, item := range values {
		if item.value != "" {
			clauses = append(clauses, item.column+" = ?")
			args = append(args, item.value)
		}
	}
	if filter.ExpiresBy != nil {
		clauses = append(clauses, "expires_at <= ?")
		args = append(args, formatTime(*filter.ExpiresBy))
	}
	if len(clauses) == 0 {
		return "", args
	}
	return " WHERE " + strings.Join(clauses, " AND "), args
}

func (q *queries) ListLandingAnomalies(ctx context.Context, filter repository.LandingAnomalyFilter) (repository.LandingAnomalyPage, error) {
	page := filter.Page.Normalize(200)
	clauses := make([]string, 0, 3)
	args := make([]any, 0, 3)
	if filter.RecoveryMissionID != "" {
		clauses = append(clauses, "request_id = ?")
		args = append(args, filter.RecoveryMissionID)
	}
	if filter.Status != "" {
		clauses = append(clauses, "status = ?")
		args = append(args, filter.Status)
	}
	if filter.DueBefore != nil {
		clauses = append(clauses, "review_due_at <= ?")
		args = append(args, formatTime(*filter.DueBefore))
	}
	where := ""
	if len(clauses) > 0 {
		where = " WHERE " + strings.Join(clauses, " AND ")
	}
	var total int
	if err := q.q.QueryRowContext(ctx, `SELECT COUNT(*) FROM landing_anomalies`+where, args...).Scan(&total); err != nil {
		return repository.LandingAnomalyPage{}, translateError("count landing_anomalies", err)
	}
	rows, err := q.q.QueryContext(ctx, landing_anomalySelect+where+` ORDER BY review_due_at ASC, id ASC LIMIT ? OFFSET ?`, append(args, page.Limit, page.Offset)...)
	if err != nil {
		return repository.LandingAnomalyPage{}, translateError("list landing_anomalies", err)
	}
	defer rows.Close()
	items := make([]domain.LandingAnomaly, 0, page.Limit)
	for rows.Next() {
		landing_anomaly, err := scanLandingAnomaly(rows)
		if err != nil {
			return repository.LandingAnomalyPage{}, fmt.Errorf("scan landing_anomaly: %w", err)
		}
		items = append(items, landing_anomaly)
	}
	if err := rows.Err(); err != nil {
		return repository.LandingAnomalyPage{}, fmt.Errorf("iterate landing_anomalies: %w", err)
	}
	return repository.LandingAnomalyPage{Items: items, Total: total}, nil
}

func (q *queries) ListAuditEvents(ctx context.Context, filter repository.AuditFilter) (repository.AuditPage, error) {
	page := filter.Page.Normalize(500)
	clauses := make([]string, 0, 4)
	args := make([]any, 0, 4)
	values := []struct{ column, value string }{
		{"entity_type", filter.EntityType}, {"entity_id", filter.EntityID}, {"actor", filter.Actor}, {"request_id", filter.RequestID},
	}
	for _, item := range values {
		if item.value != "" {
			clauses = append(clauses, item.column+" = ?")
			args = append(args, item.value)
		}
	}
	where := ""
	if len(clauses) > 0 {
		where = " WHERE " + strings.Join(clauses, " AND ")
	}
	var total int
	if err := q.q.QueryRowContext(ctx, `SELECT COUNT(*) FROM audit_events`+where, args...).Scan(&total); err != nil {
		return repository.AuditPage{}, translateError("count audit events", err)
	}
	rows, err := q.q.QueryContext(ctx, `SELECT id, request_id, actor, action, entity_type, entity_id, outcome, metadata_json, created_at
        FROM audit_events`+where+` ORDER BY created_at DESC, id DESC LIMIT ? OFFSET ?`, append(args, page.Limit, page.Offset)...)
	if err != nil {
		return repository.AuditPage{}, translateError("list audit events", err)
	}
	defer rows.Close()
	items := make([]domain.AuditEvent, 0, page.Limit)
	for rows.Next() {
		var event domain.AuditEvent
		var metadataJSON, createdAt string
		if err := rows.Scan(&event.ID, &event.RequestID, &event.Actor, &event.Action, &event.EntityType,
			&event.EntityID, &event.Outcome, &metadataJSON, &createdAt); err != nil {
			return repository.AuditPage{}, fmt.Errorf("scan audit event: %w", err)
		}
		metadata, err := decodeMetadata(metadataJSON)
		if err != nil {
			return repository.AuditPage{}, err
		}
		event.Metadata = metadata
		if event.CreatedAt, err = parseTime(createdAt); err != nil {
			return repository.AuditPage{}, err
		}
		items = append(items, event.Clone())
	}
	if err := rows.Err(); err != nil {
		return repository.AuditPage{}, fmt.Errorf("iterate audit events: %w", err)
	}
	return repository.AuditPage{Items: items, Total: total}, nil
}

func beginningOfUTCDate(day string) (time.Time, error) {
	return time.Parse("2006-01-02", day)
}
