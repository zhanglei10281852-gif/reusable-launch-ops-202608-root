package service

import (
	"context"
	"errors"

	"github.com/zhanglei10281852-gif/reusable-launch-ops-202608-root/internal/domain"
)

type BulkBoosterStageItem struct {
	Index        int                  `json:"index"`
	BoosterStage *domain.BoosterStage `json:"booster_stage,omitempty"`
	Error        string               `json:"error,omitempty"`
	Code         string               `json:"code"`
}

type BulkBoosterStageResult struct {
	Items     []BulkBoosterStageItem `json:"items"`
	Succeeded int                    `json:"succeeded"`
	Failed    int                    `json:"failed"`
}

func (s *CatalogService) BulkRegisterBoosterStages(ctx context.Context, stages []domain.BoosterStage) (BulkBoosterStageResult, error) {
	principal, _ := principalOrEmpty(ctx)
	if err := requireRole(principal, domain.RoleMissionPlanner); err != nil {
		return BulkBoosterStageResult{}, err
	}
	if len(stages) == 0 {
		return BulkBoosterStageResult{}, domain.FieldError{Field: "booster_stages", Message: "at least one booster stage is required"}
	}
	if len(stages) > 100 {
		return BulkBoosterStageResult{}, domain.FieldError{Field: "booster_stages", Message: "cannot contain more than 100 items"}
	}
	result := BulkBoosterStageResult{Items: make([]BulkBoosterStageItem, 0, len(stages))}
	var batch domain.BoosterRegistrationBatch
	for index, input := range stages {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		if !batch.AllowsNextItem() {
			result.Failed++
			result.Items = append(result.Items, BulkBoosterStageItem{Index: index, Error: "previous item failed", Code: "aborted"})
			continue
		}
		created, err := s.RegisterBoosterStage(ctx, input.Clone())
		if err != nil {
			batch.RecordFailure()
			result.Failed++
			result.Items = append(result.Items, BulkBoosterStageItem{Index: index, Error: err.Error(), Code: classifyBulkError(err)})
			continue
		}
		result.Succeeded++
		createdCopy := created.Clone()
		result.Items = append(result.Items, BulkBoosterStageItem{Index: index, BoosterStage: &createdCopy, Code: "created"})
	}
	return result, nil
}

func classifyBulkError(err error) string {
	switch {
	case errors.Is(err, domain.ErrValidation):
		return "invalid"
	case errors.Is(err, domain.ErrConflict):
		return "conflict"
	default:
		return "failed"
	}
}
