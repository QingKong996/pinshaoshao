package service

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

const (
	defaultReconciliationInterval = time.Minute
	defaultReconciliationBatch    = 100
)

type ReconciliationWorker struct {
	service  ReconciliationService
	interval time.Duration
	batch    int

	cancel context.CancelFunc
	done   chan struct{}
	once   sync.Once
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
	return &ReconciliationWorker{
		service:  service,
		interval: interval,
		batch:    batch,
	}
}

func (w *ReconciliationWorker) Start(parent context.Context) {
	if w == nil || w.service == nil || w.cancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(parent)
	w.cancel = cancel
	w.done = make(chan struct{})
	go func() {
		defer close(w.done)
		w.run(ctx)
	}()
}

func (w *ReconciliationWorker) Stop() {
	if w == nil || w.cancel == nil {
		return
	}
	w.once.Do(func() {
		w.cancel()
		<-w.done
	})
}

func (w *ReconciliationWorker) run(ctx context.Context) {
	w.process(ctx)

	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w.process(ctx)
		}
	}
}

func (w *ReconciliationWorker) process(ctx context.Context) {
	if err := w.service.ReconcileDue(ctx, w.batch); err != nil {
		slog.ErrorContext(ctx, "reconcile payments", "error", err)
	}
}
