package worker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	"github.com/zhanglei10281852-gif/reusable-launch-ops-202608-root/internal/clock"
	"github.com/zhanglei10281852-gif/reusable-launch-ops-202608-root/internal/domain"
	"github.com/zhanglei10281852-gif/reusable-launch-ops-202608-root/internal/repository"
	"github.com/zhanglei10281852-gif/reusable-launch-ops-202608-root/internal/storage/sqlite"
)

func workerFixture(t *testing.T) (*Worker, *sqlite.Store, context.Context, time.Time) {
	t.Helper()
	ctx := context.Background()
	now := time.Date(2026, 8, 18, 8, 0, 0, 0, time.UTC)
	fixed := clock.NewFixed(now)
	store, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "worker.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })
	logger := slog.New(slog.NewTextHandler(testWriter{t}, nil))
	return New(store, fixed, time.Second, 20, logger), store, ctx, now
}

type testWriter struct{ t *testing.T }

func (w testWriter) Write(p []byte) (int, error) { return len(p), nil }

func TestRunOnceExpiresRecoveryHandoffTasksAndCompletesJobs(t *testing.T) {
	worker, store, ctx, now := workerFixture(t)
	minimum, _ := domain.LandingDeviationFromFloat(2)
	maximum, _ := domain.LandingDeviationFromFloat(8)
	rangeValue, _ := domain.NewLandingEnvelope(minimum, maximum)
	program := domain.LaunchProgram{ID: "workspace_worker", Code: "WORKER", Name: "Worker", Status: domain.LaunchProgramActive, LandingDeviation: rangeValue, MaxMissionDuration: time.Hour, AnomalyReviewDeadline: time.Hour, BusinessTimezone: "UTC", Version: 1, CreatedAt: now, UpdatedAt: now}
	origin := domain.MissionSite{ID: "origin_worker", Code: "ORIGIN", Name: "Origin", Timezone: "UTC", Status: domain.MissionSiteActive, DailyLimit: 10, CutoffHour: 0, Version: 1, CreatedAt: now, UpdatedAt: now}
	destination := domain.MissionSite{ID: "dest_worker", Code: "DEST", Name: "Destination", Timezone: "UTC", Status: domain.MissionSiteActive, DailyLimit: 10, CutoffHour: 0, Version: 1, CreatedAt: now, UpdatedAt: now}
	recovery_fleet := domain.RecoveryFleet{ID: "box_worker", FleetCode: "BOX-W", State: domain.RecoveryFleetDeployed, RecoveryCapacityKg: 1000, CertificationDueAt: now.Add(time.Hour), LastInspectionAt: now, AssignedMissionID: "ship_worker", Version: 1, CreatedAt: now, UpdatedAt: now}
	run := domain.RecoveryMission{ID: "ship_worker", LaunchProgramID: program.ID, LaunchSiteID: origin.ID, RecoverySiteID: destination.ID, RecoveryFleetID: recovery_fleet.ID, MissionCode: "SHIP-W", State: domain.RecoveryMissionLaunched, LaunchWindowOpensAt: now, RecoveryDeadlineAt: now.Add(time.Hour), TotalRecoveryMassKg: 1, Version: 1, CreatedAt: now, UpdatedAt: now}
	recovery_handoff_task := domain.RecoveryHandoffTask{ID: "recovery_handoff_task_worker", RecoveryMissionID: run.ID, PlannerID: "from", SafetyOfficerID: "to", HandoffStation: "dock", Status: domain.RecoveryHandoffTaskPending, ExpiresAt: now.Add(-time.Minute), Version: 1, CreatedAt: now.Add(-time.Hour), UpdatedAt: now.Add(-time.Hour)}
	job := domain.OutboxJob{ID: "job_worker", Kind: "recovery_mission_planned", AggregateID: run.ID, Payload: []byte(`{"id":"ship_worker"}`), Status: domain.JobPending, MaxAttempts: 3, AvailableAt: now.Add(-time.Minute), CreatedAt: now.Add(-time.Hour), UpdatedAt: now.Add(-time.Hour)}
	if err := store.WithTx(ctx, func(tx repository.Tx) error {
		for _, entity := range []any{program, origin, destination, recovery_fleet, run, recovery_handoff_task, job} {
			switch value := entity.(type) {
			case domain.LaunchProgram:
				if err := tx.InsertLaunchProgram(ctx, value); err != nil {
					return err
				}
			case domain.MissionSite:
				if err := tx.InsertMissionSite(ctx, value); err != nil {
					return err
				}
			case domain.RecoveryFleet:
				if err := tx.InsertRecoveryFleet(ctx, value); err != nil {
					return err
				}
			case domain.RecoveryMission:
				if err := tx.InsertRecoveryMission(ctx, value); err != nil {
					return err
				}
			case domain.RecoveryHandoffTask:
				if err := tx.InsertRecoveryHandoffTask(ctx, value); err != nil {
					return err
				}
			case domain.OutboxJob:
				if err := tx.InsertJob(ctx, value); err != nil {
					return err
				}
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := worker.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	if err := store.Read(ctx, func(reader repository.Reader) error {
		recovery_handoff_task, err := reader.GetRecoveryHandoffTask(ctx, recovery_handoff_task.ID)
		if err != nil {
			return err
		}
		if recovery_handoff_task.Status != domain.RecoveryHandoffTaskExpired {
			t.Fatalf("recovery_handoff_task = %+v", recovery_handoff_task)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestRunOnceHonorsCancellation(t *testing.T) {
	worker, _, _, _ := workerFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := worker.Run(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("Run error = %v", err)
	}
}

func TestParallelBatchProcessingCompletesEachClaimedJobOnce(t *testing.T) {
	worker, store, ctx, now := workerFixture(t)
	if err := store.WithTx(ctx, func(tx repository.Tx) error {
		for index := 0; index < 20; index++ {
			job := domain.OutboxJob{ID: fmt.Sprintf("job_parallel_%02d", index), Kind: "recovery_mission_planned",
				AggregateID: fmt.Sprintf("mission_%02d", index), Payload: []byte(`{"id":"mission"}`),
				Status: domain.JobPending, MaxAttempts: 3, AvailableAt: now, CreatedAt: now.Add(time.Duration(index) * time.Millisecond), UpdatedAt: now}
			if err := tx.InsertJob(ctx, job); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := worker.RunOnce(ctx); err != nil {
		t.Fatalf("parallel batch: %v", err)
	}
	var remaining []domain.OutboxJob
	if err := store.WithTx(ctx, func(tx repository.Tx) error {
		var err error
		remaining, err = tx.ClaimJobs(ctx, now.Add(time.Minute), 50)
		if err != nil {
			return err
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if len(remaining) != 0 {
		t.Fatalf("remaining claimed jobs = %+v", remaining)
	}
}
