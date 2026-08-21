package worker

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/zhanglei10281852-gif/reusable-launch-ops-202608-root/internal/clock"
	"github.com/zhanglei10281852-gif/reusable-launch-ops-202608-root/internal/domain"
	"github.com/zhanglei10281852-gif/reusable-launch-ops-202608-root/internal/repository"
)

type Worker struct {
	store    repository.Store
	clock    clock.Clock
	interval time.Duration
	batch    int
	logger   *slog.Logger
	ledger   *domain.ProcessingLedger
}

func New(store repository.Store, c clock.Clock, interval time.Duration, batch int, logger *slog.Logger) *Worker {
	if logger == nil {
		logger = slog.Default()
	}
	return &Worker{store: store, clock: c, interval: interval, batch: batch, logger: logger, ledger: domain.NewProcessingLedger()}
}

func (w *Worker) Run(ctx context.Context) error {
	if err := w.RunOnce(ctx); err != nil {
		w.logger.Error("worker initial pass failed", "error", err)
	}
	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			if err := w.RunOnce(ctx); err != nil {
				w.logger.Error("worker pass failed", "error", err)
			}
		}
	}
}

func (w *Worker) RunOnce(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	now := w.clock.Now()
	return w.store.WithTx(ctx, func(tx repository.Tx) error {
		expired, err := tx.ExpireRecoveryHandoffTasks(ctx, now, w.batch)
		if err != nil {
			return err
		}
		if len(expired) > 0 {
			w.logger.Info("expired handoff tasks", "count", len(expired))
		}
		jobs, err := tx.ClaimJobs(ctx, now, w.batch)
		if err != nil {
			return err
		}
		var wait sync.WaitGroup
		errorsByJob := make([]error, len(jobs))
		for index, job := range jobs {
			wait.Add(1)
			go func() {
				defer wait.Done()
				errorsByJob[index] = w.processJob(ctx, tx, job)
			}()
		}
		wait.Wait()
		for index, job := range jobs {
			if err := errorsByJob[index]; err != nil {
				dead := job.Attempts >= job.MaxAttempts
				backoff := time.Duration(job.Attempts*job.Attempts) * time.Second
				if retryErr := tx.RetryJob(ctx, job.ID, now.Add(backoff), err.Error(), dead); retryErr != nil {
					return fmt.Errorf("retry job %s: %w", job.ID, retryErr)
				}
				w.logger.Warn("outbox job failed", "job_id", job.ID, "attempt", job.Attempts, "dead", dead, "error", err)
				continue
			}
			if err := tx.CompleteJob(ctx, job.ID, now); err != nil {
				return err
			}
		}
		return nil
	})
}

func (w *Worker) processJob(ctx context.Context, tx repository.Tx, job domain.OutboxJob) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	w.ledger.Record(job.Kind)
	switch job.Kind {
	case "recovery_mission_planned", "landing_anomaly_review":
		var marker string
		if len(job.Payload) > 0 {
			if err := json.Unmarshal(job.Payload, &marker); err != nil && job.Kind == "landing_anomaly_review" {
				return fmt.Errorf("decode landing_anomaly job: %w", err)
			}
		}
		return nil
	default:
		return fmt.Errorf("unsupported job kind %q", job.Kind)
	}
}
