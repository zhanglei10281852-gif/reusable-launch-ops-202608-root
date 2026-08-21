package domain

import (
	"errors"
	"math"
	"strings"
	"testing"
	"time"
)

func TestLandingEnvelopeBoundaries(t *testing.T) {
	min := MilliLandingDeviation(2000)
	max := MilliLandingDeviation(8000)
	rangeValue, err := NewLandingEnvelope(min, max)
	if err != nil {
		t.Fatalf("create range: %v", err)
	}
	tests := []struct {
		name  string
		value MilliLandingDeviation
		want  bool
	}{
		{name: "minimum included", value: min, want: true},
		{name: "middle included", value: 5000, want: true},
		{name: "maximum included", value: max, want: true},
		{name: "below minimum", value: 1999, want: false},
		{name: "above maximum", value: 8001, want: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := rangeValue.Contains(test.value); got != test.want {
				t.Fatalf("Contains(%d) = %v, want %v", test.value, got, test.want)
			}
		})
	}
}

func TestLandingDeviationParsingRejectsInvalidValues(t *testing.T) {
	for _, value := range []float64{-197, 101, math.NaN()} {
		_, err := LandingDeviationFromFloat(value)
		if err == nil {
			t.Fatalf("LandingDeviationFromFloat(%v) succeeded", value)
		}
		if !errors.Is(err, ErrValidation) {
			t.Fatalf("error %v does not wrap validation", err)
		}
	}
}

func TestBoosterStageTransitionTable(t *testing.T) {
	now := time.Date(2026, 8, 18, 8, 0, 0, 0, time.UTC)
	base := BoosterStage{State: BoosterStageHangared, ExpiresAt: now.Add(24 * time.Hour)}
	cases := []struct {
		name string
		from BoosterStageState
		to   BoosterStageState
		want bool
	}{
		{"hangared to flight ready", BoosterStageHangared, BoosterStageFlightReady, true},
		{"flight ready to assigned", BoosterStageFlightReady, BoosterStageAssigned, true},
		{"assigned to in flight", BoosterStageAssigned, BoosterStageInFlight, true},
		{"in flight to landed", BoosterStageInFlight, BoosterStageLanded, true},
		{"landed to refurbished", BoosterStageLanded, BoosterStageRefurbished, true},
		{"landed to quarantine", BoosterStageLanded, BoosterStageQuarantined, true},
		{"quarantine to retired", BoosterStageQuarantined, BoosterStageRetired, true},
		{"hangared to refurbished", BoosterStageHangared, BoosterStageRefurbished, false},
		{"refurbished to flight ready", BoosterStageRefurbished, BoosterStageFlightReady, false},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			batch := base
			batch.State = test.from
			err := batch.Transition(test.to, now)
			if (err == nil) != test.want {
				t.Fatalf("transition %s -> %s error = %v, want allowed=%v", test.from, test.to, err, test.want)
			}
			if test.want && batch.State != test.to {
				t.Fatalf("state = %s, want %s", batch.State, test.to)
			}
		})
	}
}

func TestExpiredBoosterStageCanOnlyBeDestroyedOrQuarantined(t *testing.T) {
	now := time.Date(2026, 8, 18, 8, 0, 0, 0, time.UTC)
	batch := BoosterStage{State: BoosterStageLanded, ExpiresAt: now.Add(-time.Minute)}
	if err := batch.Transition(BoosterStageRefurbished, now); !errors.Is(err, ErrConflict) {
		t.Fatalf("expired release error = %v, want conflict", err)
	}
	batch.State = BoosterStageLanded
	if err := batch.Transition(BoosterStageQuarantined, now); err != nil {
		t.Fatalf("expired quarantine failed: %v", err)
	}
}

func TestRecoveryMissionTransitionSetsTimestamps(t *testing.T) {
	now := time.Date(2026, 8, 18, 8, 0, 0, 0, time.UTC)
	run := RecoveryMission{State: RecoveryMissionPlanned, LaunchWindowOpensAt: now, RecoveryDeadlineAt: now.Add(2 * time.Hour)}
	if err := run.Transition(RecoveryMissionCleared, now); err != nil {
		t.Fatalf("pack: %v", err)
	}
	if err := run.Transition(RecoveryMissionLaunched, now.Add(time.Minute)); err != nil {
		t.Fatalf("start: %v", err)
	}
	if run.LaunchedAt == nil || !run.LaunchedAt.Equal(now.Add(time.Minute)) {
		t.Fatalf("launched_at = %v", run.LaunchedAt)
	}
	if err := run.Transition(RecoveryMissionRecovered, now.Add(time.Hour)); err != nil {
		t.Fatalf("arrive: %v", err)
	}
	if err := run.Transition(RecoveryMissionClosed, now.Add(2*time.Hour)); err != nil {
		t.Fatalf("close: %v", err)
	}
	if run.ClosedAt == nil {
		t.Fatal("closed_at is nil")
	}
}

func TestRecoveryMissionRejectsSkippedState(t *testing.T) {
	run := RecoveryMission{State: RecoveryMissionPlanned}
	err := run.Transition(RecoveryMissionRecovered, time.Now())
	if !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("error = %v, want invalid transition", err)
	}
}

func TestRecoveryHandoffTaskResolutionAndExpiry(t *testing.T) {
	now := time.Date(2026, 8, 18, 8, 0, 0, 0, time.UTC)
	recovery_handoff_task := RecoveryHandoffTask{Status: RecoveryHandoffTaskPending, ExpiresAt: now.Add(time.Hour)}
	if err := recovery_handoff_task.Resolve(RecoveryHandoffTaskApproved, "seal intact", now); err != nil {
		t.Fatalf("accept: %v", err)
	}
	if recovery_handoff_task.Status != RecoveryHandoffTaskApproved || recovery_handoff_task.ResolvedAt == nil {
		t.Fatalf("recovery_handoff_task after accept = %+v", recovery_handoff_task)
	}
	recovery_handoff_task = RecoveryHandoffTask{Status: RecoveryHandoffTaskPending, ExpiresAt: now.Add(-time.Minute)}
	if err := recovery_handoff_task.Resolve(RecoveryHandoffTaskApproved, "", now); !errors.Is(err, ErrExpired) {
		t.Fatalf("expired accept error = %v", err)
	}
	if err := recovery_handoff_task.Resolve(RecoveryHandoffTaskExpired, "expired", now); err != nil {
		t.Fatalf("expire: %v", err)
	}
}

func TestLandingAnomalyAggregatesSamples(t *testing.T) {
	now := time.Date(2026, 8, 18, 8, 0, 0, 0, time.UTC)
	landing_anomaly := LandingAnomaly{Status: LandingAnomalyOpen}
	samples := []TelemetrySample{
		{LandingDeviation: 9200, RecordedAt: now.Add(10 * time.Minute)},
		{LandingDeviation: 8500, RecordedAt: now.Add(5 * time.Minute)},
		{LandingDeviation: 11000, RecordedAt: now.Add(20 * time.Minute)},
	}
	for _, sample := range samples {
		landing_anomaly.Include(sample, now)
	}
	if landing_anomaly.SampleCount != 3 || landing_anomaly.Minimum != 8500 || landing_anomaly.Maximum != 11000 {
		t.Fatalf("aggregate = %+v", landing_anomaly)
	}
	if !landing_anomaly.FirstSampleAt.Equal(now.Add(5*time.Minute)) || !landing_anomaly.LastSampleAt.Equal(now.Add(20*time.Minute)) {
		t.Fatalf("sample window = %v..%v", landing_anomaly.FirstSampleAt, landing_anomaly.LastSampleAt)
	}
}

func TestLandingAnomalyDecisionTable(t *testing.T) {
	now := time.Now().UTC()
	for _, decision := range []LandingAnomalyStatus{LandingAnomalyCleared, LandingAnomalyRejected} {
		landing_anomaly := LandingAnomaly{Status: LandingAnomalyReviewing}
		if err := landing_anomaly.Decide(decision, now); err != nil {
			t.Fatalf("decision %s: %v", decision, err)
		}
		if landing_anomaly.Status != decision {
			t.Fatalf("status = %s, want %s", landing_anomaly.Status, decision)
		}
	}
	landing_anomaly := LandingAnomaly{Status: LandingAnomalyCleared}
	if err := landing_anomaly.Decide(LandingAnomalyRejected, now); !errors.Is(err, ErrInvalidTransition) {
		t.Fatalf("decide closed landing_anomaly = %v", err)
	}
}

func TestMissionSiteBusinessDayUsesCutoffAndTimezone(t *testing.T) {
	mission_site := MissionSite{Timezone: "Asia/Shanghai", CutoffHour: 6}
	before, err := mission_site.BusinessDay(time.Date(2026, 8, 18, 21, 30, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if before != "2026-08-18" {
		t.Fatalf("business day = %s", before)
	}
	after, err := mission_site.BusinessDay(time.Date(2026, 8, 18, 22, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if after != "2026-08-19" {
		t.Fatalf("business day after cutoff = %s", after)
	}
}

func TestRecoveryFleetEligibility(t *testing.T) {
	now := time.Date(2026, 8, 18, 8, 0, 0, 0, time.UTC)
	base := RecoveryFleet{State: RecoveryFleetStandby, RecoveryCapacityKg: 1000, CertificationDueAt: now.Add(time.Hour)}
	if err := base.EligibleFor(now, 1000); err != nil {
		t.Fatalf("capacity boundary: %v", err)
	}
	if err := base.EligibleFor(now, 1001); !errors.Is(err, ErrCapacityExceeded) {
		t.Fatalf("capacity overflow = %v", err)
	}
	base.State = RecoveryFleetAssigned
	if err := base.EligibleFor(now, 1); !errors.Is(err, ErrConflict) {
		t.Fatalf("reserved recovery_fleet = %v", err)
	}
}

func TestReadinessEvaluate(t *testing.T) {
	report := MissionReadiness{RecoveryMissionState: RecoveryMissionRecovered, ExpectedBoosterStageCount: 2, RecoveredBoosterStageCount: 2, PendingRecoveryHandoff: true}
	report.Evaluate()
	if report.Complete || len(report.Blockers) != 1 || report.Blockers[0] != "pending handoff task" {
		t.Fatalf("report = %+v", report)
	}
	report.PendingRecoveryHandoff = false
	report.Evaluate()
	if !report.Complete {
		t.Fatalf("resolved report = %+v", report)
	}
}

func TestAuditAndJobCloneIsolation(t *testing.T) {
	event := AuditEvent{Metadata: map[string]string{"one": "1"}}
	clone := event.Clone()
	clone.Metadata["one"] = "2"
	if event.Metadata["one"] != "1" {
		t.Fatal("audit metadata was shared")
	}
	job := OutboxJob{Payload: []byte("payload")}
	jobClone := job.Clone()
	jobClone.Payload[0] = 'P'
	if string(job.Payload) != "payload" {
		t.Fatal("job payload was shared")
	}
}

func TestMissionWindowChecksLaunchProgramLimitAndExpiry(t *testing.T) {
	now := time.Date(2026, 8, 18, 8, 0, 0, 0, time.UTC)
	program := LaunchProgram{MaxMissionDuration: 2 * time.Hour}
	batch := BoosterStage{ExpiresAt: now.Add(4 * time.Hour)}
	valid := MissionWindow{StartAt: now.Add(time.Hour), FinishAt: now.Add(2 * time.Hour)}
	if err := valid.Validate(program, []BoosterStage{batch}, now); err != nil {
		t.Fatalf("valid window: %v", err)
	}
	tooLong := MissionWindow{StartAt: now.Add(time.Hour), FinishAt: now.Add(4 * time.Hour)}
	if err := tooLong.Validate(program, []BoosterStage{batch}, now); !errors.Is(err, ErrConflict) {
		t.Fatalf("long window = %v", err)
	}
	batch.ExpiresAt = now.Add(90 * time.Minute)
	if err := valid.Validate(program, []BoosterStage{batch}, now); !errors.Is(err, ErrConflict) {
		t.Fatalf("expired batch window = %v", err)
	}
}

func TestPrincipalActionMatrix(t *testing.T) {
	cases := []struct {
		role   Role
		action Action
		want   bool
	}{
		{RoleMissionPlanner, ActionPlanMission, true},
		{RoleMissionPlanner, ActionInvestigateLandingAnomaly, false},
		{RoleRecoveryController, ActionRecordTelemetry, true},
		{RoleRecoveryController, ActionFleetCatalogWrite, false},
		{RoleFlightSafetyOfficer, ActionInvestigateLandingAnomaly, true},
		{RoleComplianceAnalyst, ActionReadAudit, true},
		{RoleComplianceAnalyst, ActionManageMission, false},
	}
	for _, test := range cases {
		principal := Principal{Role: test.role}
		if got := principal.CanAction(test.action); got != test.want {
			t.Fatalf("%s %s = %v, want %v", test.role, test.action, got, test.want)
		}
	}
}

func TestIdentifierNormalizationAndValidation(t *testing.T) {
	if got := NormalizeCode("  data-zone-sh-01 "); got != "DATA-ZONE-SH-01" {
		t.Fatalf("normalized code = %q", got)
	}
	for _, value := range []string{"A", "with spaces", "ümlaut", "", strings.Repeat("X", 65)} {
		if err := ValidateBusinessCode("code", value); err == nil {
			t.Fatalf("invalid code %q passed", value)
		}
	}
	for _, value := range []string{"valid-key", "request-1234", strings.Repeat("x", 128)} {
		if err := ValidateIdempotencyKey(value); err != nil {
			t.Fatalf("valid idempotency key %q: %v", value, err)
		}
	}
	for _, value := range []string{"short", "line\nbreak", strings.Repeat("x", 129)} {
		if err := ValidateIdempotencyKey(value); err == nil {
			t.Fatalf("invalid idempotency key %q passed", value)
		}
	}
}

func TestTerminalStateHelpers(t *testing.T) {
	if !RecoveryMissionClosed.IsTerminal() || !RecoveryMissionCancelled.IsTerminal() || RecoveryMissionRecovered.IsTerminal() {
		t.Fatal("run terminal states are incorrect")
	}
	if !BoosterStageRefurbished.IsTerminal() || !BoosterStageRetired.IsTerminal() || BoosterStageQuarantined.IsTerminal() {
		t.Fatal("booster stage terminal states are incorrect")
	}
	if !LandingAnomalyCleared.IsResolved() || !LandingAnomalyRejected.IsResolved() || LandingAnomalyOpen.IsResolved() {
		t.Fatal("landing_anomaly resolved states are incorrect")
	}
}
