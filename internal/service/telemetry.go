package service

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/zhanglei10281852-gif/reusable-launch-ops-202608-root/internal/domain"
	"github.com/zhanglei10281852-gif/reusable-launch-ops-202608-root/internal/identity"
	"github.com/zhanglei10281852-gif/reusable-launch-ops-202608-root/internal/repository"
)

type TelemetryService struct{ dependencies }

type RecordTelemetrySampleInput struct {
	RecoveryMissionID string
	TelemetryChannel  string
	Sequence          int64
	LandingDeviation  domain.MilliLandingDeviation
	RecordedAt        time.Time
}

func (s *TelemetryService) RecordTelemetrySample(ctx context.Context, input RecordTelemetrySampleInput) (domain.TelemetrySample, *domain.LandingAnomaly, error) {
	principal, _ := principalOrEmpty(ctx)
	if err := requireRole(principal, domain.RoleRecoveryController, domain.RoleMissionPlanner); err != nil {
		return domain.TelemetrySample{}, nil, err
	}
	now := s.clock.Now()
	sample := domain.TelemetrySample{ID: identity.New("obs"), RecoveryMissionID: input.RecoveryMissionID, TelemetryChannel: input.TelemetryChannel, Sequence: input.Sequence, LandingDeviation: input.LandingDeviation, RecordedAt: input.RecordedAt.UTC(), ReceivedAt: now}
	if err := sample.Validate(); err != nil {
		return domain.TelemetrySample{}, nil, err
	}
	var landing_anomaly *domain.LandingAnomaly
	err := s.store.WithTx(ctx, func(tx repository.Tx) error {
		run, err := tx.GetRecoveryMission(ctx, input.RecoveryMissionID)
		if err != nil {
			return err
		}
		program, err := tx.GetLaunchProgram(ctx, run.LaunchProgramID)
		if err != nil {
			return err
		}
		if run.State != domain.RecoveryMissionLaunched && run.State != domain.RecoveryMissionRecovered {
			return domain.ConflictError{Resource: "recovery_mission", Reason: "telemetry requires a launched or recovered mission"}
		}
		if err := tx.InsertTelemetrySample(ctx, sample); err != nil {
			return err
		}
		if program.LandingDeviation.Contains(sample.LandingDeviation) {
			return s.audit.Record(ctx, tx, "telemetry_sample_recorded", "recovery_mission", run.ID, "success", map[string]string{"in_range": "true"})
		}
		active, err := tx.GetActiveLandingAnomaly(ctx, run.ID)
		if err != nil && !errors.Is(err, domain.ErrNotFound) {
			return err
		}
		if err == nil && !active.Status.AcceptsTelemetryAggregation() {
			err = fmt.Errorf("active anomaly cannot aggregate telemetry: %w", domain.ErrNotFound)
		}
		if errors.Is(err, domain.ErrNotFound) {
			active = domain.LandingAnomaly{ID: identity.New("drift"), RecoveryMissionID: run.ID, Status: domain.LandingAnomalyOpen, ReviewDueAt: now.Add(program.AnomalyReviewDeadline), Version: 1, CreatedAt: now, UpdatedAt: now}
			active.Include(sample, now)
			if err := tx.InsertLandingAnomaly(ctx, active); err != nil {
				return err
			}
		} else {
			before := active.Version
			active.Include(sample, now)
			if err := tx.UpdateLandingAnomaly(ctx, active, before); err != nil {
				return err
			}
		}
		items, err := tx.ListRecoveryMissionBoosters(ctx, run.ID)
		if err != nil {
			return err
		}
		for _, batch := range items {
			if batch.State == domain.BoosterStageInFlight || batch.State == domain.BoosterStageLanded {
				batch.State = domain.BoosterStageQuarantined
				batch.QuarantineNote = fmt.Sprintf("landing anomaly %s", active.ID)
				batch.UpdatedAt = now
				if err := tx.UpdateBoosterStage(ctx, batch, batch.Version); err != nil {
					return err
				}
			}
		}
		payload := []byte(active.ID)
		if err := tx.InsertJob(ctx, domain.OutboxJob{ID: identity.New("job"), Kind: "landing_anomaly_review", AggregateID: active.ID, Payload: payload, Status: domain.JobPending, MaxAttempts: 5, AvailableAt: now, CreatedAt: now, UpdatedAt: now}); err != nil {
			return err
		}
		landing_anomaly = &active
		return s.audit.Record(ctx, tx, "landing_anomaly_opened", "landing_anomaly", active.ID, "success", map[string]string{"recovery_mission_id": run.ID})
	})
	return sample, landing_anomaly, err
}
