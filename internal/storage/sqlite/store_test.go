package sqlite

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/zhanglei10281852-gif/reusable-launch-ops-202608-root/internal/domain"
	"github.com/zhanglei10281852-gif/reusable-launch-ops-202608-root/internal/repository"
)

func testStore(t *testing.T) (*Store, context.Context, time.Time) {
	t.Helper()
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "launchops.db")
	store, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })
	now := time.Date(2026, 8, 18, 8, 0, 0, 0, time.UTC)
	return store, ctx, now
}

func seedCatalog(t *testing.T, store *Store, ctx context.Context, now time.Time) (domain.LaunchProgram, domain.MissionSite, domain.MissionSite, domain.RecoveryFleet, domain.BoosterStage) {
	t.Helper()
	minimum, _ := domain.LandingDeviationFromFloat(0.8)
	maximum, _ := domain.LandingDeviationFromFloat(0.99)
	rangeValue, _ := domain.NewLandingEnvelope(minimum, maximum)
	program := domain.LaunchProgram{ID: "program_1", Code: "RLV-1", Name: "Coastal recovery program", Status: domain.LaunchProgramActive, LandingDeviation: rangeValue, MaxMissionDuration: 24 * time.Hour, AnomalyReviewDeadline: 4 * time.Hour, BusinessTimezone: "Asia/Shanghai", Version: 1, CreatedAt: now, UpdatedAt: now}
	origin := domain.MissionSite{ID: "mission_site_1", Code: "ZONE-1", Name: "Feature source", Timezone: "Asia/Shanghai", Status: domain.MissionSiteActive, DailyLimit: 10, CutoffHour: 6, Version: 1, CreatedAt: now, UpdatedAt: now}
	destination := domain.MissionSite{ID: "mission_site_2", Code: "ZONE-2", Name: "Mission target", Timezone: "Asia/Shanghai", Status: domain.MissionSiteActive, DailyLimit: 10, CutoffHour: 6, Version: 1, CreatedAt: now, UpdatedAt: now}
	recovery_fleet := domain.RecoveryFleet{ID: "fleet_1", FleetCode: "SEA-GUARDIAN-1", State: domain.RecoveryFleetStandby, RecoveryCapacityKg: 1000, CertificationDueAt: now.Add(48 * time.Hour), LastInspectionAt: now, Version: 1, CreatedAt: now, UpdatedAt: now}
	batch := domain.BoosterStage{ID: "stage_1", LaunchProgramID: program.ID, LaunchSiteID: origin.ID, SerialNumber: "BST-1", VehicleFamily: "tianque-r1", FlightCount: 2, RecoveryMassKg: 100, State: domain.BoosterStageFlightReady, ExpiresAt: now.Add(48 * time.Hour), Version: 1, CreatedAt: now, UpdatedAt: now}
	err := store.WithTx(ctx, func(tx repository.Tx) error {
		if err := tx.InsertLaunchProgram(ctx, program); err != nil {
			return err
		}
		if err := tx.InsertMissionSite(ctx, origin); err != nil {
			return err
		}
		if err := tx.InsertMissionSite(ctx, destination); err != nil {
			return err
		}
		if err := tx.InsertRecoveryFleet(ctx, recovery_fleet); err != nil {
			return err
		}
		return tx.InsertBoosterStage(ctx, batch)
	})
	if err != nil {
		t.Fatalf("seed catalog: %v", err)
	}
	return program, origin, destination, recovery_fleet, batch
}

func TestOpenAppliesMigrationsAndEnablesForeignKeys(t *testing.T) {
	store, ctx, _ := testStore(t)
	if err := store.Ping(ctx); err != nil {
		t.Fatal(err)
	}
	var tableCount int
	if err := store.Read(ctx, func(reader repository.Reader) error {
		_, err := reader.GetLaunchProgram(ctx, "missing")
		if !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite_%'`).Scan(&tableCount); err != nil {
		t.Fatal(err)
	}
	if tableCount < 15 {
		t.Fatalf("table count = %d, want at least 15", tableCount)
	}
	var foreignKeys int
	if err := store.db.QueryRowContext(ctx, `PRAGMA foreign_keys`).Scan(&foreignKeys); err != nil {
		t.Fatal(err)
	}
	if foreignKeys != 1 {
		t.Fatalf("foreign_keys = %d", foreignKeys)
	}
}

func TestTransactionRollsBackAllEntities(t *testing.T) {
	store, ctx, now := testStore(t)
	minimum, _ := domain.LandingDeviationFromFloat(2)
	maximum, _ := domain.LandingDeviationFromFloat(8)
	rangeValue, _ := domain.NewLandingEnvelope(minimum, maximum)
	program := domain.LaunchProgram{ID: "workspace_roll", Code: "ROLL", Name: "Rollback", Status: domain.LaunchProgramActive, LandingDeviation: rangeValue, MaxMissionDuration: time.Hour, AnomalyReviewDeadline: time.Hour, BusinessTimezone: "UTC", Version: 1, CreatedAt: now, UpdatedAt: now}
	err := store.WithTx(ctx, func(tx repository.Tx) error {
		if err := tx.InsertLaunchProgram(ctx, program); err != nil {
			return err
		}
		return errors.New("force rollback")
	})
	if err == nil {
		t.Fatal("rollback transaction returned nil")
	}
	if err := store.Read(ctx, func(reader repository.Reader) error {
		_, err := reader.GetLaunchProgram(ctx, program.ID)
		return err
	}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("program after rollback error = %v", err)
	}
}

func TestRepositoryReadsAndDeepCopiesBoosterStage(t *testing.T) {
	store, ctx, now := testStore(t)
	_, origin, _, _, batch := seedCatalog(t, store, ctx, now)
	got, err := storeReadBoosterStage(store, ctx, batch.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.LaunchSiteID != origin.ID || got.State != domain.BoosterStageFlightReady {
		t.Fatalf("booster stage = %+v", got)
	}
	got.QuarantineNote = "local mutation"
	again, err := storeReadBoosterStage(store, ctx, batch.ID)
	if err != nil {
		t.Fatal(err)
	}
	if again.QuarantineNote != "" {
		t.Fatalf("stored booster stage was mutated: %+v", again)
	}
}

func storeReadBoosterStage(store *Store, ctx context.Context, id string) (domain.BoosterStage, error) {
	var result domain.BoosterStage
	err := store.Read(ctx, func(reader repository.Reader) error {
		var err error
		result, err = reader.GetBoosterStage(ctx, id)
		return err
	})
	return result, err
}

func TestOptimisticVersionRejectsStaleUpdate(t *testing.T) {
	store, ctx, now := testStore(t)
	_, _, _, _, batch := seedCatalog(t, store, ctx, now)
	first, err := storeReadBoosterStage(store, ctx, batch.ID)
	if err != nil {
		t.Fatal(err)
	}
	second := first
	first.State = domain.BoosterStageAssigned
	first.UpdatedAt = now.Add(time.Minute)
	if err := store.WithTx(ctx, func(tx repository.Tx) error { return tx.UpdateBoosterStage(ctx, first, first.Version) }); err != nil {
		t.Fatal(err)
	}
	second.State = domain.BoosterStageAssigned
	second.UpdatedAt = now.Add(2 * time.Minute)
	err = store.WithTx(ctx, func(tx repository.Tx) error { return tx.UpdateBoosterStage(ctx, second, second.Version) })
	if !errors.Is(err, domain.ErrVersionConflict) {
		t.Fatalf("stale update error = %v", err)
	}
}

func TestRecoveryMissionFilterPaginationAndOrdering(t *testing.T) {
	store, ctx, now := testStore(t)
	program, origin, destination, recovery_fleet, batch := seedCatalog(t, store, ctx, now)
	secondBoosterStage := batch
	secondBoosterStage.ID = "stage_2"
	secondBoosterStage.SerialNumber = "EXT-2"
	if err := store.WithTx(ctx, func(tx repository.Tx) error { return tx.InsertBoosterStage(ctx, secondBoosterStage) }); err != nil {
		t.Fatal(err)
	}
	recovery_missions := []domain.RecoveryMission{
		{ID: "ship_1", LaunchProgramID: program.ID, LaunchSiteID: origin.ID, RecoverySiteID: destination.ID, RecoveryFleetID: recovery_fleet.ID, MissionCode: "REF-1", State: domain.RecoveryMissionPlanned, LaunchWindowOpensAt: now.Add(time.Hour), RecoveryDeadlineAt: now.Add(2 * time.Hour), TotalRecoveryMassKg: 100, Version: 1, CreatedAt: now, UpdatedAt: now},
		{ID: "ship_2", LaunchProgramID: program.ID, LaunchSiteID: origin.ID, RecoverySiteID: destination.ID, RecoveryFleetID: recovery_fleet.ID, MissionCode: "REF-2", State: domain.RecoveryMissionCleared, LaunchWindowOpensAt: now.Add(2 * time.Hour), RecoveryDeadlineAt: now.Add(3 * time.Hour), TotalRecoveryMassKg: 100, Version: 1, CreatedAt: now, UpdatedAt: now},
	}
	if err := store.WithTx(ctx, func(tx repository.Tx) error {
		for _, run := range recovery_missions {
			if err := tx.InsertRecoveryMission(ctx, run); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	var page repository.RecoveryMissionPage
	err := store.Read(ctx, func(reader repository.Reader) error {
		var err error
		page, err = reader.ListRecoveryMissions(ctx, repository.RecoveryMissionFilter{Page: repository.PageRequest{Limit: 1, Sort: "launch_window_opens_at"}, LaunchProgramID: program.ID})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 2 || len(page.Items) != 1 || page.Items[0].ID != "ship_1" {
		t.Fatalf("page = %+v", page)
	}
}

func TestRecoveryMissionFilteredTotalMatchesPageCriteria(t *testing.T) {
	store, ctx, now := testStore(t)
	program, origin, destination, fleet, _ := seedCatalog(t, store, ctx, now)
	runs := []domain.RecoveryMission{
		{ID: "filter_planned", LaunchProgramID: program.ID, LaunchSiteID: origin.ID, RecoverySiteID: destination.ID, RecoveryFleetID: fleet.ID, MissionCode: "FILTER-PLANNED", State: domain.RecoveryMissionPlanned, LaunchWindowOpensAt: now.Add(time.Hour), RecoveryDeadlineAt: now.Add(2 * time.Hour), TotalRecoveryMassKg: 1, Version: 1, CreatedAt: now, UpdatedAt: now},
		{ID: "filter_cleared", LaunchProgramID: program.ID, LaunchSiteID: origin.ID, RecoverySiteID: destination.ID, RecoveryFleetID: fleet.ID, MissionCode: "FILTER-CLEARED", State: domain.RecoveryMissionCleared, LaunchWindowOpensAt: now.Add(2 * time.Hour), RecoveryDeadlineAt: now.Add(3 * time.Hour), TotalRecoveryMassKg: 1, Version: 1, CreatedAt: now, UpdatedAt: now},
	}
	if err := store.WithTx(ctx, func(tx repository.Tx) error {
		for _, run := range runs {
			if err := tx.InsertRecoveryMission(ctx, run); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	var page repository.RecoveryMissionPage
	if err := store.Read(ctx, func(reader repository.Reader) error {
		var err error
		page, err = reader.ListRecoveryMissions(ctx, repository.RecoveryMissionFilter{
			Page: repository.PageRequest{Limit: 10}, LaunchProgramID: program.ID, State: domain.RecoveryMissionCleared,
		})
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if page.Total != 1 || len(page.Items) != 1 || page.Items[0].ID != "filter_cleared" {
		t.Fatalf("filtered page = %+v", page)
	}
}

func TestIdempotencyRecordCopiesResponse(t *testing.T) {
	store, ctx, now := testStore(t)
	record := repository.IdempotencyRecord{Scope: "scope", Key: "key", RequestHash: "hash", ResponseCode: 201, ResponseBody: []byte("body"), ExpiresAt: now.Add(time.Hour), CreatedAt: now}
	if err := store.WithTx(ctx, func(tx repository.Tx) error { return tx.PutIdempotency(ctx, record) }); err != nil {
		t.Fatal(err)
	}
	var got repository.IdempotencyRecord
	if err := store.Read(ctx, func(reader repository.Reader) error {
		var err error
		got, err = reader.GetIdempotency(ctx, record.Scope, record.Key)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	got.ResponseBody[0] = 'B'
	var again repository.IdempotencyRecord
	if err := store.Read(ctx, func(reader repository.Reader) error {
		var err error
		again, err = reader.GetIdempotency(ctx, record.Scope, record.Key)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if string(again.ResponseBody) != "body" {
		t.Fatalf("response body = %q", again.ResponseBody)
	}
}

func TestOutboxClaimRetryAndCompletion(t *testing.T) {
	store, ctx, now := testStore(t)
	job := domain.OutboxJob{ID: "job_1", Kind: "recovery_mission_planned", AggregateID: "ship_1", Payload: []byte("{}"), Status: domain.JobPending, MaxAttempts: 2, AvailableAt: now, CreatedAt: now, UpdatedAt: now}
	if err := store.WithTx(ctx, func(tx repository.Tx) error { return tx.InsertJob(ctx, job) }); err != nil {
		t.Fatal(err)
	}
	var claimed []domain.OutboxJob
	if err := store.WithTx(ctx, func(tx repository.Tx) error {
		var err error
		claimed, err = tx.ClaimJobs(ctx, now, 10)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if len(claimed) != 1 || claimed[0].Attempts != 1 || claimed[0].Status != domain.JobRunning {
		t.Fatalf("claimed = %+v", claimed)
	}
	if err := store.WithTx(ctx, func(tx repository.Tx) error {
		return tx.RetryJob(ctx, job.ID, now.Add(time.Minute), "temporary", false)
	}); err != nil {
		t.Fatal(err)
	}
	if err := store.WithTx(ctx, func(tx repository.Tx) error {
		jobs, err := tx.ClaimJobs(ctx, now.Add(2*time.Minute), 10)
		if err != nil || len(jobs) != 1 {
			return errors.New("job was not re-claimed")
		}
		return tx.CompleteJob(ctx, jobs[0].ID, now.Add(2*time.Minute))
	}); err != nil {
		t.Fatal(err)
	}
}

func TestRestartRecoversPersistedRows(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "restart.db")
	now := time.Date(2026, 8, 18, 8, 0, 0, 0, time.UTC)
	store, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	_, _, _, _, batch := seedCatalog(t, store, ctx, now)
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	got, err := storeReadBoosterStage(reopened, ctx, batch.ID)
	if err != nil || got.ID != batch.ID {
		t.Fatalf("recovered booster stage = %+v, error = %v", got, err)
	}
}

func TestForeignKeyRejectsUnknownLaunchProgram(t *testing.T) {
	store, ctx, now := testStore(t)
	batch := domain.BoosterStage{ID: "orphan", LaunchProgramID: "missing", LaunchSiteID: "missing", SerialNumber: "BST", VehicleFamily: "tianque-r1", FlightCount: 1, RecoveryMassKg: 1, State: domain.BoosterStageHangared, ExpiresAt: now.Add(time.Hour), Version: 1, CreatedAt: now, UpdatedAt: now}
	err := store.WithTx(ctx, func(tx repository.Tx) error { return tx.InsertBoosterStage(ctx, batch) })
	if err == nil {
		t.Fatal("orphan insert succeeded")
	}
}

func TestReadinessCountsRelatedRows(t *testing.T) {
	store, ctx, now := testStore(t)
	program, origin, destination, recovery_fleet, batch := seedCatalog(t, store, ctx, now)
	run := domain.RecoveryMission{ID: "ship_report", LaunchProgramID: program.ID, LaunchSiteID: origin.ID, RecoverySiteID: destination.ID, RecoveryFleetID: recovery_fleet.ID, MissionCode: "REPORT-1", State: domain.RecoveryMissionRecovered, LaunchWindowOpensAt: now, RecoveryDeadlineAt: now.Add(time.Hour), TotalRecoveryMassKg: batch.RecoveryMassKg, Version: 1, CreatedAt: now, UpdatedAt: now}
	if err := store.WithTx(ctx, func(tx repository.Tx) error {
		if err := tx.InsertRecoveryMission(ctx, run); err != nil {
			return err
		}
		batch.State = domain.BoosterStageLanded
		batch.RecoveryMissionID = run.ID
		if err := tx.UpdateBoosterStage(ctx, batch, batch.Version); err != nil {
			return err
		}
		return tx.InsertRecoveryMissionBooster(ctx, domain.RecoveryMissionBooster{RecoveryMissionID: run.ID, BoosterStageID: batch.ID, AddedAt: now})
	}); err != nil {
		t.Fatal(err)
	}
	var report domain.MissionReadiness
	if err := store.Read(ctx, func(reader repository.Reader) error {
		var err error
		report, err = reader.GetMissionReadiness(ctx, run.ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if report.ExpectedBoosterStageCount != 1 || report.RecoveredBoosterStageCount != 1 || !report.Complete {
		t.Fatalf("report = %+v", report)
	}
}
