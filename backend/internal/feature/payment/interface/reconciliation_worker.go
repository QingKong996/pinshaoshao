package interfaces

import (
	"context"
	"log/slog"
	"time"

	"pinshaoshao/internal/worker"
)

const (
	defaultReconciliationInterval = time.Minute
	defaultReconciliationBatch    = 100
)

type ReconciliationWorker struct {
	service ReconciliationService
	batch   int
	poller  *worker.Poller
}

type ReconciliationService interface {
	ReconcileDue(ctx context.Context, limit int) error
}

func NewReconciliationWorker(
	service ReconciliationService,
	interval time.Duration,
	batch int,
) *ReconciliationWorker {
	if interval <= 0 {
		interval = defaultReconciliationInterval
	}
	if batch <= 0 {
		batch = defaultReconciliationBatch
	}
	w := &ReconciliationWorker{
		service: service,
		batch:   batch,
	}
	if service != nil {
		w.poller = worker.New(interval, w.process)
	}
	return w
}

func (w *ReconciliationWorker) Start(parent context.Context) {
	if w == nil || w.poller == nil {
		return
	}
	w.poller.Start(parent)
}

func (w *ReconciliationWorker) Stop() {
	if w == nil || w.poller == nil {
		return
	}
	w.poller.Stop()
}

func (w *ReconciliationWorker) process(ctx context.Context) {
	if err := w.service.ReconcileDue(ctx, w.batch); err != nil {
		slog.ErrorContext(ctx, "reconcile payments", "error", err)
	}
}
