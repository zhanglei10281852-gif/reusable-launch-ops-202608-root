PRAGMA foreign_keys = ON;

CREATE TABLE users (
    id TEXT PRIMARY KEY,
    email TEXT NOT NULL UNIQUE COLLATE NOCASE,
    display_name TEXT NOT NULL,
    password_hash TEXT NOT NULL,
    role TEXT NOT NULL,
    status TEXT NOT NULL,
    version INTEGER NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
CREATE TABLE sessions (
    id TEXT PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES users(id),
    token_hash TEXT NOT NULL UNIQUE,
    expires_at TEXT NOT NULL,
    revoked_at TEXT,
    created_at TEXT NOT NULL
);
CREATE INDEX idx_sessions_user_expiry ON sessions(user_id, expires_at);

CREATE TABLE launch_programs (
    id TEXT PRIMARY KEY,
    code TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL,
    status TEXT NOT NULL,
    minimum_landing_deviation_millis INTEGER NOT NULL,
    maximum_landing_deviation_millis INTEGER NOT NULL,
    max_mission_duration_seconds INTEGER NOT NULL,
    anomaly_review_deadline_seconds INTEGER NOT NULL,
    business_timezone TEXT NOT NULL,
    version INTEGER NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
CREATE TABLE mission_sites (
    id TEXT PRIMARY KEY,
    code TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL,
    timezone TEXT NOT NULL,
    status TEXT NOT NULL,
    daily_limit INTEGER NOT NULL,
    cutoff_hour INTEGER NOT NULL,
    version INTEGER NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
CREATE TABLE booster_stages (
    id TEXT PRIMARY KEY,
    launch_program_id TEXT NOT NULL REFERENCES launch_programs(id),
    launch_site_id TEXT NOT NULL REFERENCES mission_sites(id),
    serial_number TEXT NOT NULL,
    vehicle_family TEXT NOT NULL,
    flight_count INTEGER NOT NULL,
    recovery_mass_kg INTEGER NOT NULL,
    state TEXT NOT NULL,
    expires_at TEXT NOT NULL,
    request_id TEXT,
    quarantine_note TEXT NOT NULL DEFAULT '',
    version INTEGER NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    UNIQUE(launch_program_id, serial_number)
);
CREATE INDEX idx_booster_stages_state ON booster_stages(state, expires_at);
CREATE INDEX idx_booster_stages_mission_site ON booster_stages(launch_site_id, created_at);
CREATE TABLE recovery_fleets (
    id TEXT PRIMARY KEY,
    fleet_code TEXT NOT NULL UNIQUE,
    state TEXT NOT NULL,
    recovery_capacity_kg INTEGER NOT NULL,
    certification_due_at TEXT NOT NULL,
    last_inspected_at TEXT NOT NULL,
    assigned_mission_id TEXT,
    version INTEGER NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
CREATE INDEX idx_recovery_fleets_state_certification ON recovery_fleets(state, certification_due_at);
CREATE TABLE recovery_missions (
    id TEXT PRIMARY KEY,
    launch_program_id TEXT NOT NULL REFERENCES launch_programs(id),
    launch_site_id TEXT NOT NULL REFERENCES mission_sites(id),
    recovery_site_id TEXT NOT NULL REFERENCES mission_sites(id),
    recovery_fleet_id TEXT NOT NULL REFERENCES recovery_fleets(id),
    mission_code TEXT NOT NULL UNIQUE,
    state TEXT NOT NULL,
    launch_window_opens_at TEXT NOT NULL,
    recovery_deadline_at TEXT NOT NULL,
    launched_at TEXT,
    recovered_at TEXT,
    closed_at TEXT,
    total_recovery_mass_kg INTEGER NOT NULL,
    version INTEGER NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
CREATE INDEX idx_recovery_missions_route_window ON recovery_missions(launch_site_id, recovery_site_id, launch_window_opens_at);
CREATE INDEX idx_recovery_missions_state ON recovery_missions(state, recovery_deadline_at);
CREATE TABLE recovery_mission_boosters (
    request_id TEXT NOT NULL REFERENCES recovery_missions(id) ON DELETE CASCADE,
    booster_stage_id TEXT NOT NULL UNIQUE REFERENCES booster_stages(id),
    added_at TEXT NOT NULL,
    PRIMARY KEY(request_id, booster_stage_id)
);
CREATE TABLE recovery_handoff_tasks (
    id TEXT PRIMARY KEY,
    request_id TEXT NOT NULL REFERENCES recovery_missions(id),
    planner_id TEXT NOT NULL,
    safety_officer_id TEXT NOT NULL,
    handoff_station TEXT NOT NULL,
    status TEXT NOT NULL,
    expires_at TEXT NOT NULL,
    resolved_at TEXT,
    resolution_note TEXT NOT NULL DEFAULT '',
    version INTEGER NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
CREATE UNIQUE INDEX idx_recovery_handoff_task_pending_run ON recovery_handoff_tasks(request_id) WHERE status = 'pending';
CREATE INDEX idx_recovery_handoff_task_expiry ON recovery_handoff_tasks(status, expires_at);
CREATE TABLE telemetry_samples (
    id TEXT PRIMARY KEY,
    request_id TEXT NOT NULL REFERENCES recovery_missions(id),
    telemetry_channel TEXT NOT NULL,
    sequence INTEGER NOT NULL,
    landing_deviation_millis INTEGER NOT NULL,
    recorded_at TEXT NOT NULL,
    received_at TEXT NOT NULL,
    UNIQUE(request_id, telemetry_channel, sequence)
);
CREATE INDEX idx_samples_run_time ON telemetry_samples(request_id, recorded_at);
CREATE TABLE landing_anomalies (
    id TEXT PRIMARY KEY,
    request_id TEXT NOT NULL REFERENCES recovery_missions(id),
    status TEXT NOT NULL,
    first_sample_at TEXT NOT NULL,
    last_sample_at TEXT NOT NULL,
    minimum_landing_deviation_millis INTEGER NOT NULL,
    maximum_landing_deviation_millis INTEGER NOT NULL,
    sample_count INTEGER NOT NULL,
    review_due_at TEXT NOT NULL,
    version INTEGER NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
CREATE UNIQUE INDEX idx_landing_anomaly_active_run ON landing_anomalies(request_id) WHERE status IN ('open', 'reviewing');
CREATE INDEX idx_landing_anomaly_review_due ON landing_anomalies(status, review_due_at);
CREATE TABLE anomaly_dispositions (
    id TEXT PRIMARY KEY,
    landing_anomaly_id TEXT NOT NULL REFERENCES landing_anomalies(id),
    flight_safety_officer TEXT NOT NULL,
    decision TEXT NOT NULL,
    rationale TEXT NOT NULL,
    created_at TEXT NOT NULL
);
CREATE TABLE audit_events (
    id TEXT PRIMARY KEY,
    request_id TEXT NOT NULL,
    actor TEXT NOT NULL,
    action TEXT NOT NULL,
    entity_type TEXT NOT NULL,
    entity_id TEXT NOT NULL,
    outcome TEXT NOT NULL,
    metadata_json TEXT NOT NULL,
    created_at TEXT NOT NULL
);
CREATE INDEX idx_audit_entity ON audit_events(entity_type, entity_id, created_at);
CREATE INDEX idx_audit_request ON audit_events(request_id);
CREATE TABLE idempotency_records (
    scope TEXT NOT NULL,
    idempotency_key TEXT NOT NULL,
    request_hash TEXT NOT NULL,
    response_code INTEGER NOT NULL,
    response_body BLOB NOT NULL,
    expires_at TEXT NOT NULL,
    created_at TEXT NOT NULL,
    PRIMARY KEY(scope, idempotency_key)
);
CREATE TABLE outbox_jobs (
    id TEXT PRIMARY KEY,
    kind TEXT NOT NULL,
    aggregate_id TEXT NOT NULL,
    payload BLOB NOT NULL,
    status TEXT NOT NULL,
    attempts INTEGER NOT NULL DEFAULT 0,
    max_attempts INTEGER NOT NULL,
    available_at TEXT NOT NULL,
    locked_at TEXT,
    last_error TEXT NOT NULL DEFAULT '',
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL
);
CREATE INDEX idx_outbox_claim ON outbox_jobs(status, available_at, created_at);
