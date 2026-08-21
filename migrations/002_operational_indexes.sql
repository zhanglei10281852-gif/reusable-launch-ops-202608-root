CREATE INDEX idx_booster_stages_run_state ON booster_stages(request_id, state);
CREATE INDEX idx_recovery_missions_workspace_created ON recovery_missions(launch_program_id, created_at);
CREATE INDEX idx_recovery_handoff_tasks_custodians ON recovery_handoff_tasks(safety_officer_id, status, created_at);
CREATE INDEX idx_jobs_aggregate ON outbox_jobs(kind, aggregate_id, created_at);
