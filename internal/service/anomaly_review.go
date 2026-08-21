package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/zhanglei10281852-gif/reusable-launch-ops-202608-root/internal/domain"
	"github.com/zhanglei10281852-gif/reusable-launch-ops-202608-root/internal/identity"
	"github.com/zhanglei10281852-gif/reusable-launch-ops-202608-root/internal/repository"
)

type ReviewService struct{ dependencies }

func (s *ReviewService) StartReview(ctx context.Context, landing_anomalyID string) (domain.LandingAnomaly, error) {
	principal, _ := principalOrEmpty(ctx)
	if err := requireRole(principal, domain.RoleFlightSafetyOfficer); err != nil {
		return domain.LandingAnomaly{}, err
	}
	var result domain.LandingAnomaly
	err := s.store.WithTx(ctx, func(tx repository.Tx) error {
		landing_anomaly, err := tx.GetLandingAnomaly(ctx, landing_anomalyID)
		if err != nil {
			return err
		}
		before := landing_anomaly.Version
		if err := landing_anomaly.StartReview(s.clock.Now()); err != nil {
			return err
		}
		if err := tx.UpdateLandingAnomaly(ctx, landing_anomaly, before); err != nil {
			return err
		}
		result = landing_anomaly
		return s.audit.Record(ctx, tx, "landing_anomaly_review_started", "landing_anomaly", landing_anomaly.ID, "success", nil)
	})
	return result, err
}

type DecideInput struct {
	LandingAnomalyID string
	Decision         domain.LandingAnomalyStatus
	Rationale        string
}

func (s *ReviewService) Decide(ctx context.Context, input DecideInput) (domain.LandingAnomaly, error) {
	principal, _ := principalOrEmpty(ctx)
	if err := requireRole(principal, domain.RoleFlightSafetyOfficer); err != nil {
		return domain.LandingAnomaly{}, err
	}
	if strings.TrimSpace(input.Rationale) == "" {
		return domain.LandingAnomaly{}, domain.FieldError{Field: "rationale", Message: "is required"}
	}
	var result domain.LandingAnomaly
	err := s.store.WithTx(ctx, func(tx repository.Tx) error {
		landing_anomaly, err := tx.GetLandingAnomaly(ctx, input.LandingAnomalyID)
		if err != nil {
			return err
		}
		before := landing_anomaly.Version
		if err := landing_anomaly.Decide(input.Decision, s.clock.Now()); err != nil {
			return err
		}
		if err := tx.UpdateLandingAnomaly(ctx, landing_anomaly, before); err != nil {
			return err
		}
		run, err := tx.GetRecoveryMission(ctx, landing_anomaly.RecoveryMissionID)
		if err != nil {
			return err
		}
		items, err := tx.ListRecoveryMissionBoosters(ctx, run.ID)
		if err != nil {
			return err
		}
		now := s.clock.Now()
		for _, batch := range items {
			switch input.Decision {
			case domain.LandingAnomalyCleared:
				if batch.State != domain.BoosterStageQuarantined {
					continue
				}
				batch.State = domain.BoosterStageRefurbished
				batch.QuarantineNote = ""
			case domain.LandingAnomalyRejected:
				if batch.State != domain.BoosterStageQuarantined {
					continue
				}
				batch.State = domain.BoosterStageRetired
				batch.QuarantineNote = strings.TrimSpace(input.Rationale)
			default:
				return fmt.Errorf("unsupported review decision: %w", domain.ErrValidation)
			}
			batch.UpdatedAt = now
			if err := tx.UpdateBoosterStage(ctx, batch, batch.Version); err != nil {
				return err
			}
		}
		decision := domain.AnomalyDisposition{ID: identity.New("decision"), LandingAnomalyID: landing_anomaly.ID, Reviewer: principal.UserID, Decision: input.Decision, Rationale: strings.TrimSpace(input.Rationale), CreatedAt: now}
		if err := tx.InsertAnomalyDisposition(ctx, decision); err != nil {
			return err
		}
		result = landing_anomaly
		return s.audit.Record(ctx, tx, "landing_anomaly_decided", "landing_anomaly", landing_anomaly.ID, "success", map[string]string{"decision": string(input.Decision)})
	})
	return result, err
}

func (s *ReviewService) EnsureReviewable(ctx context.Context, landing_anomalyID string) error {
	return s.store.Read(ctx, func(reader repository.Reader) error {
		landing_anomaly, err := reader.GetLandingAnomaly(ctx, landing_anomalyID)
		if err != nil {
			return err
		}
		if landing_anomaly.Status != domain.LandingAnomalyOpen && landing_anomaly.Status != domain.LandingAnomalyReviewing {
			return errors.New("landing_anomaly is already decided")
		}
		return nil
	})
}
