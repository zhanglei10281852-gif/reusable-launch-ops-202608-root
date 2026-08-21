package domain

type Action string

const (
	ActionFleetCatalogWrite         Action = "catalog_write"
	ActionPlanMission               Action = "plan_recovery_mission"
	ActionManageMission             Action = "manage_recovery_mission"
	ActionResolveRecoveryHandoff    Action = "resolve_recovery_handoff"
	ActionRecordTelemetry           Action = "record_telemetry"
	ActionInvestigateLandingAnomaly Action = "investigate_landing_anomaly"
	ActionReadOperations            Action = "read_operations"
	ActionReadAudit                 Action = "read_audit"
)

var roleActions = map[Role]map[Action]bool{
	RoleMissionPlanner:      {ActionFleetCatalogWrite: true, ActionPlanMission: true, ActionManageMission: true, ActionResolveRecoveryHandoff: true, ActionRecordTelemetry: true, ActionReadOperations: true, ActionReadAudit: true},
	RoleRecoveryController:  {ActionManageMission: true, ActionResolveRecoveryHandoff: true, ActionRecordTelemetry: true, ActionReadOperations: true},
	RoleFlightSafetyOfficer: {ActionInvestigateLandingAnomaly: true, ActionReadOperations: true},
	RoleComplianceAnalyst:   {ActionReadOperations: true, ActionReadAudit: true},
}

func (p Principal) CanAction(action Action) bool {
	return roleActions[p.Role][action]
}
