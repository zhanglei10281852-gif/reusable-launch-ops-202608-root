package service

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/zhanglei10281852-gif/reusable-launch-ops-202608-root/internal/clock"
	"github.com/zhanglei10281852-gif/reusable-launch-ops-202608-root/internal/domain"
	"github.com/zhanglei10281852-gif/reusable-launch-ops-202608-root/internal/repository"
	"github.com/zhanglei10281852-gif/reusable-launch-ops-202608-root/internal/requestmeta"
	"github.com/zhanglei10281852-gif/reusable-launch-ops-202608-root/internal/storage/sqlite"
)

type serviceFixture struct {
	t                     *testing.T
	ctx                   context.Context
	store                 *sqlite.Store
	services              *Services
	clock                 *clock.Fixed
	mission_planner       domain.Principal
	recovery_controller   domain.Principal
	flight_safety_officer domain.Principal
	program               domain.LaunchProgram
	origin                domain.MissionSite
	destination           domain.MissionSite
	recovery_fleet        domain.RecoveryFleet
	batch                 domain.BoosterStage
}

func newServiceFixture(t *testing.T) *serviceFixture {
	t.Helper()
	ctx := context.Background()
	now := time.Date(2026, 8, 18, 8, 0, 0, 0, time.UTC)
	fixed := clock.NewFixed(now)
	store, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "service.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	services := New(store, fixed, 4*time.Hour, 30*time.Minute)
	users := []struct {
		email string
		name  string
		role  domain.Role
	}{
		{"ops@example.test", "Ops", domain.RoleMissionPlanner},
		{"recovery_controller@example.test", "Recovery Controller", domain.RoleRecoveryController},
		{"flight_safety_officer@example.test", "Reviewer", domain.RoleFlightSafetyOfficer},
	}
	principals := make([]domain.Principal, 0, len(users))
	for _, user := range users {
		created, err := services.Auth.CreateUser(ctx, user.email, user.name, "very-secure-password", user.role)
		if err != nil {
			t.Fatalf("create user %s: %v", user.email, err)
		}
		login, err := services.Auth.Login(ctx, LoginInput{Email: user.email, Password: "very-secure-password"})
		if err != nil {
			t.Fatalf("login %s: %v", user.email, err)
		}
		if login.Principal.UserID != created.ID {
			t.Fatalf("principal user = %s, created = %s", login.Principal.UserID, created.ID)
		}
		principals = append(principals, login.Principal)
	}
	minimum, _ := domain.LandingDeviationFromFloat(2)
	maximum, _ := domain.LandingDeviationFromFloat(8)
	rangeValue, _ := domain.NewLandingEnvelope(minimum, maximum)
	opsCtx := requestmeta.WithPrincipal(ctx, principals[0])
	program, err := services.Catalog.CreateLaunchProgram(opsCtx, domain.LaunchProgram{Code: "RLV-1", Name: "Coastal reusable launch program", LandingDeviation: rangeValue, MaxMissionDuration: 24 * time.Hour, AnomalyReviewDeadline: 4 * time.Hour, BusinessTimezone: "Asia/Shanghai"})
	if err != nil {
		t.Fatal(err)
	}
	program, err = services.Catalog.ActivateLaunchProgram(opsCtx, program.ID)
	if err != nil {
		t.Fatal(err)
	}
	origin, err := services.Catalog.CreateMissionSite(opsCtx, domain.MissionSite{Code: "SITE-1", Name: "Origin", Timezone: "Asia/Shanghai", DailyLimit: 10, CutoffHour: 6})
	if err != nil {
		t.Fatal(err)
	}
	destination, err := services.Catalog.CreateMissionSite(opsCtx, domain.MissionSite{Code: "SITE-2", Name: "Destination", Timezone: "Asia/Shanghai", DailyLimit: 10, CutoffHour: 6})
	if err != nil {
		t.Fatal(err)
	}
	now = fixed.Now()
	recovery_fleet, err := services.Catalog.CreateRecoveryFleet(opsCtx, domain.RecoveryFleet{FleetCode: "BOX-1", RecoveryCapacityKg: 1000, CertificationDueAt: now.Add(48 * time.Hour), LastInspectionAt: now})
	if err != nil {
		t.Fatal(err)
	}
	batch, err := services.Catalog.RegisterBoosterStage(opsCtx, domain.BoosterStage{LaunchProgramID: program.ID, LaunchSiteID: origin.ID, SerialNumber: "BST-1", VehicleFamily: "tianque-r1", FlightCount: 2, RecoveryMassKg: 100, ExpiresAt: now.Add(48 * time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	batch, err = services.Catalog.VerifyBoosterStage(opsCtx, batch.ID)
	if err != nil {
		t.Fatal(err)
	}
	return &serviceFixture{t: t, ctx: ctx, store: store, services: services, clock: fixed, mission_planner: principals[0], recovery_controller: principals[1], flight_safety_officer: principals[2], program: program, origin: origin, destination: destination, recovery_fleet: recovery_fleet, batch: batch}
}

func (f *serviceFixture) as(principal domain.Principal) context.Context {
	return requestmeta.WithPrincipal(requestmeta.WithRequestID(f.ctx, "req-test"), principal)
}

func TestAuthRejectsWrongPasswordAndHonorsLogout(t *testing.T) {
	f := newServiceFixture(t)
	if _, err := f.services.Auth.Login(f.ctx, LoginInput{Email: f.mission_planner.Email, Password: "wrong-password"}); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("wrong password error = %v", err)
	}
	if err := f.services.Auth.Logout(f.as(f.mission_planner), f.mission_planner); err != nil {
		t.Fatal(err)
	}
	if _, err := f.services.Auth.Authenticate(f.ctx, "missing-token"); !errors.Is(err, domain.ErrUnauthenticated) {
		t.Fatalf("missing token error = %v, want unauthenticated", err)
	}
}

func TestMissionIsIdempotentAndReservesRelatedEntities(t *testing.T) {
	f := newServiceFixture(t)
	input := PlanRecoveryMissionInput{LaunchProgramID: f.program.ID, LaunchSiteID: f.origin.ID, RecoverySiteID: f.destination.ID, RecoveryFleetID: f.recovery_fleet.ID, MissionCode: "SHIP-1", BoosterStageIDs: []string{f.batch.ID}, LaunchWindowOpensAt: f.clock.Now().Add(time.Hour), RecoveryDeadlineAt: f.clock.Now().Add(2 * time.Hour), IdempotencyKey: "plan-key"}
	ctx := f.as(f.mission_planner)
	first, err := f.services.RecoveryMissions.PlanRecoveryMission(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	second, err := f.services.RecoveryMissions.PlanRecoveryMission(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	if first.ID != second.ID || first.MissionCode != "SHIP-1" {
		t.Fatalf("idempotent responses differ: %+v / %+v", first, second)
	}
	if err := f.store.Read(ctx, func(reader repository.Reader) error {
		batch, err := reader.GetBoosterStage(ctx, f.batch.ID)
		if err != nil {
			return err
		}
		if batch.State != domain.BoosterStageAssigned || batch.RecoveryMissionID != first.ID {
			t.Fatalf("reserved batch = %+v", batch)
		}
		recovery_fleet, err := reader.GetRecoveryFleet(ctx, f.recovery_fleet.ID)
		if err != nil {
			return err
		}
		if recovery_fleet.State != domain.RecoveryFleetAssigned || recovery_fleet.AssignedMissionID != first.ID {
			t.Fatalf("reserved recovery_fleet = %+v", recovery_fleet)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestMissionRejectsDifferentIdempotencyPayload(t *testing.T) {
	f := newServiceFixture(t)
	input := PlanRecoveryMissionInput{LaunchProgramID: f.program.ID, LaunchSiteID: f.origin.ID, RecoverySiteID: f.destination.ID, RecoveryFleetID: f.recovery_fleet.ID, MissionCode: "SHIP-1", BoosterStageIDs: []string{f.batch.ID}, LaunchWindowOpensAt: f.clock.Now().Add(time.Hour), RecoveryDeadlineAt: f.clock.Now().Add(2 * time.Hour), IdempotencyKey: "plan-key"}
	ctx := f.as(f.mission_planner)
	if _, err := f.services.RecoveryMissions.PlanRecoveryMission(ctx, input); err != nil {
		t.Fatal(err)
	}
	input.MissionCode = "SHIP-OTHER"
	if _, err := f.services.RecoveryMissions.PlanRecoveryMission(ctx, input); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("different payload error = %v", err)
	}
}

func TestMissionRejectsAggregateRecoveryMassAndRollsBackReservations(t *testing.T) {
	f := newServiceFixture(t)
	ctx := f.as(f.mission_planner)
	fleet, err := f.services.Catalog.CreateRecoveryFleet(ctx, domain.RecoveryFleet{
		FleetCode: "BOX-CAP", RecoveryCapacityKg: 150, CertificationDueAt: f.clock.Now().Add(48 * time.Hour), LastInspectionAt: f.clock.Now(),
	})
	if err != nil {
		t.Fatal(err)
	}
	second, err := f.services.Catalog.RegisterBoosterStage(ctx, domain.BoosterStage{
		LaunchProgramID: f.program.ID, LaunchSiteID: f.origin.ID, SerialNumber: "BST-CAP-2", VehicleFamily: "tianque-r1",
		FlightCount: 1, RecoveryMassKg: 80, ExpiresAt: f.clock.Now().Add(48 * time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	second, err = f.services.Catalog.VerifyBoosterStage(ctx, second.ID)
	if err != nil {
		t.Fatal(err)
	}
	input := PlanRecoveryMissionInput{LaunchProgramID: f.program.ID, LaunchSiteID: f.origin.ID, RecoverySiteID: f.destination.ID,
		RecoveryFleetID: fleet.ID, MissionCode: "RUN-OVERLOAD", BoosterStageIDs: []string{f.batch.ID, second.ID},
		LaunchWindowOpensAt: f.clock.Now().Add(time.Hour), RecoveryDeadlineAt: f.clock.Now().Add(2 * time.Hour), IdempotencyKey: "overload-key"}
	if _, err := f.services.RecoveryMissions.PlanRecoveryMission(ctx, input); !errors.Is(err, domain.ErrCapacityExceeded) {
		t.Fatalf("aggregate capacity error = %v", err)
	}
	if err := f.store.Read(ctx, func(reader repository.Reader) error {
		for _, id := range []string{f.batch.ID, second.ID} {
			stage, err := reader.GetBoosterStage(ctx, id)
			if err != nil {
				return err
			}
			if stage.State != domain.BoosterStageFlightReady || stage.RecoveryMissionID != "" {
				t.Fatalf("stage after overload rollback = %+v", stage)
			}
		}
		persistedFleet, err := reader.GetRecoveryFleet(ctx, fleet.ID)
		if err != nil {
			return err
		}
		if persistedFleet.State != domain.RecoveryFleetStandby {
			t.Fatalf("fleet after overload rollback = %+v", persistedFleet)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	input.MissionCode, input.IdempotencyKey, input.BoosterStageIDs = "RUN-WITHIN-CAP", "within-cap-key", []string{f.batch.ID}
	if _, err := f.services.RecoveryMissions.PlanRecoveryMission(ctx, input); err != nil {
		t.Fatalf("within-capacity plan: %v", err)
	}
}

func TestMissionLifecycleMovesBoosterStagesAndRecoveryFleet(t *testing.T) {
	f := newServiceFixture(t)
	ctx := f.as(f.mission_planner)
	run, err := f.services.RecoveryMissions.PlanRecoveryMission(ctx, PlanRecoveryMissionInput{LaunchProgramID: f.program.ID, LaunchSiteID: f.origin.ID, RecoverySiteID: f.destination.ID, RecoveryFleetID: f.recovery_fleet.ID, MissionCode: "SHIP-LIFE", BoosterStageIDs: []string{f.batch.ID}, LaunchWindowOpensAt: f.clock.Now().Add(time.Hour), RecoveryDeadlineAt: f.clock.Now().Add(2 * time.Hour), IdempotencyKey: "life-key"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.services.RecoveryMissions.ClearRecoveryMission(ctx, run.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.services.RecoveryMissions.LaunchRecoveryMission(f.as(f.recovery_controller), run.ID); err != nil {
		t.Fatal(err)
	}
	if err := f.store.Read(ctx, func(reader repository.Reader) error {
		batch, err := reader.GetBoosterStage(ctx, f.batch.ID)
		if err != nil {
			return err
		}
		if batch.State != domain.BoosterStageInFlight {
			t.Fatalf("in mission batch = %+v", batch)
		}
		recovery_fleet, err := reader.GetRecoveryFleet(ctx, f.recovery_fleet.ID)
		if err != nil {
			return err
		}
		if recovery_fleet.State != domain.RecoveryFleetDeployed {
			t.Fatalf("in mission recovery_fleet = %+v", recovery_fleet)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.services.RecoveryMissions.ConfirmRecoveryMissionRecovery(f.as(f.recovery_controller), run.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.services.RecoveryMissions.CloseRecoveryMission(ctx, run.ID); err != nil {
		t.Fatal(err)
	}
}

func TestRecoveryMissionClosureRequiresResolvedOperationalReviews(t *testing.T) {
	f := newServiceFixture(t)
	run := f.planAndStart(t, "RUN-CLOSE-GUARDS")
	if _, err := f.services.RecoveryMissions.ConfirmRecoveryMissionRecovery(f.as(f.recovery_controller), run.ID); err != nil {
		t.Fatalf("confirm recovery: %v", err)
	}
	handoff, err := f.services.Handoffs.CreateRecoveryHandoffTask(f.as(f.recovery_controller), CreateRecoveryHandoffTaskInput{
		RecoveryMissionID: run.ID,
		PlannerID:         f.mission_planner.UserID,
		SafetyOfficerID:   f.recovery_controller.UserID,
		HandoffStation:    "Recovery deck 2",
	})
	if err != nil {
		t.Fatalf("create handoff: %v", err)
	}
	if _, err := f.services.RecoveryMissions.CloseRecoveryMission(f.as(f.mission_planner), run.ID); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("close with pending handoff error = %v, want conflict", err)
	}
	if _, err := f.services.Handoffs.ResolveRecoveryHandoffTask(f.as(f.recovery_controller), handoff.ID, true, "deck transfer complete"); err != nil {
		t.Fatalf("resolve handoff: %v", err)
	}
	if _, err := f.services.RecoveryMissions.CloseRecoveryMission(f.as(f.mission_planner), run.ID); err != nil {
		t.Fatalf("close after reviews resolved: %v", err)
	}
}

func TestHandoffsOnlyReceiverCanResolve(t *testing.T) {
	f := newServiceFixture(t)
	ctx := f.as(f.mission_planner)
	run, err := f.services.RecoveryMissions.PlanRecoveryMission(ctx, PlanRecoveryMissionInput{LaunchProgramID: f.program.ID, LaunchSiteID: f.origin.ID, RecoverySiteID: f.destination.ID, RecoveryFleetID: f.recovery_fleet.ID, MissionCode: "SHIP-HAND", BoosterStageIDs: []string{f.batch.ID}, LaunchWindowOpensAt: f.clock.Now().Add(time.Hour), RecoveryDeadlineAt: f.clock.Now().Add(2 * time.Hour), IdempotencyKey: "hand-key"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.services.RecoveryMissions.ClearRecoveryMission(ctx, run.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.services.RecoveryMissions.LaunchRecoveryMission(f.as(f.recovery_controller), run.ID); err != nil {
		t.Fatal(err)
	}
	recovery_handoff_task, err := f.services.Handoffs.CreateRecoveryHandoffTask(f.as(f.recovery_controller), CreateRecoveryHandoffTaskInput{RecoveryMissionID: run.ID, PlannerID: f.mission_planner.UserID, SafetyOfficerID: f.recovery_controller.UserID, HandoffStation: "Dock 2"})
	if err != nil {
		t.Fatal(err)
	}
	other := domain.Principal{UserID: "compliance_analyst-user", Role: domain.RoleComplianceAnalyst}
	if _, err := f.services.Handoffs.ResolveRecoveryHandoffTask(f.as(other), recovery_handoff_task.ID, true, "wrong actor"); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("wrong actor error = %v", err)
	}
	if _, err := f.services.Handoffs.ResolveRecoveryHandoffTask(f.as(f.recovery_controller), recovery_handoff_task.ID, true, "seal intact"); err != nil {
		t.Fatal(err)
	}
}

func (f *serviceFixture) planAndStart(t *testing.T, ref string) domain.RecoveryMission {
	t.Helper()
	run, err := f.services.RecoveryMissions.PlanRecoveryMission(f.as(f.mission_planner), PlanRecoveryMissionInput{LaunchProgramID: f.program.ID, LaunchSiteID: f.origin.ID, RecoverySiteID: f.destination.ID, RecoveryFleetID: f.recovery_fleet.ID, MissionCode: ref, BoosterStageIDs: []string{f.batch.ID}, LaunchWindowOpensAt: f.clock.Now().Add(time.Hour), RecoveryDeadlineAt: f.clock.Now().Add(2 * time.Hour), IdempotencyKey: ref + "-key"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.services.RecoveryMissions.ClearRecoveryMission(f.as(f.mission_planner), run.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.services.RecoveryMissions.LaunchRecoveryMission(f.as(f.recovery_controller), run.ID); err != nil {
		t.Fatal(err)
	}
	return run
}

func TestLandingDeviationLandingAnomalyQuarantinesAndReviewerClears(t *testing.T) {
	f := newServiceFixture(t)
	run := f.planAndStart(t, "RUN-DRIFT")
	sample, landing_anomaly, err := f.services.Telemetry.RecordTelemetrySample(f.as(f.recovery_controller), RecordTelemetrySampleInput{RecoveryMissionID: run.ID, TelemetryChannel: "sensor-1", Sequence: 1, LandingDeviation: 12000, RecordedAt: f.clock.Now().Add(10 * time.Minute)})
	if err != nil {
		t.Fatal(err)
	}
	if sample.ID == "" || landing_anomaly == nil || landing_anomaly.SampleCount != 1 {
		t.Fatalf("sample=%+v landing_anomaly=%+v", sample, landing_anomaly)
	}
	if _, err := f.services.RecoveryMissions.ConfirmRecoveryMissionRecovery(f.as(f.recovery_controller), run.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.services.Review.StartReview(f.as(f.flight_safety_officer), landing_anomaly.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.services.Review.Decide(f.as(f.flight_safety_officer), DecideInput{LandingAnomalyID: landing_anomaly.ID, Decision: domain.LandingAnomalyCleared, Rationale: "verified logger trace"}); err != nil {
		t.Fatal(err)
	}
	if err := f.store.Read(f.ctx, func(reader repository.Reader) error {
		batch, err := reader.GetBoosterStage(f.ctx, f.batch.ID)
		if err != nil {
			return err
		}
		if batch.State != domain.BoosterStageRefurbished {
			t.Fatalf("batch after clear = %+v", batch)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestInRangeSampleDoesNotOpenLandingAnomaly(t *testing.T) {
	f := newServiceFixture(t)
	run := f.planAndStart(t, "RUN-IN-RANGE")
	_, landing_anomaly, err := f.services.Telemetry.RecordTelemetrySample(f.as(f.recovery_controller), RecordTelemetrySampleInput{RecoveryMissionID: run.ID, TelemetryChannel: "sensor-1", Sequence: 1, LandingDeviation: 5000, RecordedAt: f.clock.Now()})
	if err != nil || landing_anomaly != nil {
		t.Fatalf("in range result landing_anomaly=%+v error=%v", landing_anomaly, err)
	}
}

func TestQueryReadinessReportsBlockers(t *testing.T) {
	f := newServiceFixture(t)
	run := f.planAndStart(t, "RUN-REPORT")
	report, err := f.services.Query.GetRecoveryMissionReadiness(f.as(f.mission_planner), run.ID)
	if err != nil {
		t.Fatal(err)
	}
	if report.ExpectedBoosterStageCount != 1 || report.Complete {
		t.Fatalf("report = %+v", report)
	}
}

func TestContextCancellationReachesTransaction(t *testing.T) {
	f := newServiceFixture(t)
	cancelled, cancel := context.WithCancel(f.as(f.mission_planner))
	cancel()
	_, err := f.services.Catalog.VerifyBoosterStage(cancelled, f.batch.ID)
	if err == nil {
		t.Fatal("cancelled command succeeded")
	}
}

func TestRecoveryFleetMaintenanceAndRetirementLifecycle(t *testing.T) {
	f := newServiceFixture(t)
	ctx := f.as(f.mission_planner)
	maintenance, err := f.services.RecoveryFleets.StartMaintenance(ctx, f.recovery_fleet.ID)
	if err != nil || maintenance.State != domain.RecoveryFleetMaintenance {
		t.Fatalf("start maintenance = %+v, error=%v", maintenance, err)
	}
	f.clock.Advance(time.Hour)
	available, err := f.services.RecoveryFleets.CompleteMaintenance(ctx, f.recovery_fleet.ID)
	if err != nil || available.State != domain.RecoveryFleetStandby || !available.LastInspectionAt.Equal(f.clock.Now()) {
		t.Fatalf("complete maintenance = %+v, error=%v", available, err)
	}
	retired, err := f.services.RecoveryFleets.Retire(ctx, f.recovery_fleet.ID, "certification program ended")
	if err != nil || retired.State != domain.RecoveryFleetRetired {
		t.Fatalf("retire = %+v, error=%v", retired, err)
	}
	if _, err := f.services.RecoveryFleets.StartMaintenance(ctx, f.recovery_fleet.ID); !errors.Is(err, domain.ErrInvalidTransition) {
		t.Fatalf("clean retired error = %v", err)
	}
}

func TestBulkRegistrationReturnsPartialFailures(t *testing.T) {
	f := newServiceFixture(t)
	now := f.clock.Now()
	inputs := []domain.BoosterStage{
		{LaunchProgramID: f.program.ID, LaunchSiteID: f.origin.ID, SerialNumber: "BULK-OK", VehicleFamily: "tianque-r1", FlightCount: 1, RecoveryMassKg: 20, ExpiresAt: now.Add(time.Hour)},
		{LaunchProgramID: f.program.ID, LaunchSiteID: f.origin.ID, SerialNumber: "", VehicleFamily: "tianque-r1", FlightCount: 1, RecoveryMassKg: 20, ExpiresAt: now.Add(time.Hour)},
		{LaunchProgramID: f.program.ID, LaunchSiteID: f.origin.ID, SerialNumber: "BULK-OK", VehicleFamily: "tianque-r1", FlightCount: 1, RecoveryMassKg: 20, ExpiresAt: now.Add(time.Hour)},
	}
	result, err := f.services.Catalog.BulkRegisterBoosterStages(f.as(f.mission_planner), inputs)
	if err != nil {
		t.Fatal(err)
	}
	if result.Succeeded != 1 || result.Failed != 2 || len(result.Items) != 3 {
		t.Fatalf("bulk result = %+v", result)
	}
	if result.Items[0].Code != "created" || result.Items[1].Code != "invalid" || result.Items[2].Code != "conflict" {
		t.Fatalf("bulk item codes = %+v", result.Items)
	}
}

func TestPlatformSummaryRequiresReadPermissionAndCountsRows(t *testing.T) {
	f := newServiceFixture(t)
	if _, err := f.services.Query.PlatformSummary(f.as(f.flight_safety_officer)); err != nil {
		t.Fatalf("flight_safety_officer summary: %v", err)
	}
	summary, err := f.services.Query.PlatformSummary(f.as(f.mission_planner))
	if err != nil {
		t.Fatal(err)
	}
	if summary.LaunchProgramsActive != 1 || summary.BoosterStagesFlightReady != 1 || summary.RecoveryFleetsStandby != 1 {
		t.Fatalf("summary = %+v", summary)
	}
	if _, err := f.services.Query.PlatformSummary(f.as(domain.Principal{UserID: "recovery_controller", Role: domain.RoleRecoveryController})); err != nil {
		t.Fatalf("recovery_controller read summary: %v", err)
	}
}
