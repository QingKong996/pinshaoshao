package interfaces

import (
	"context"
	"log/slog"
	"time"

	"pinshaoshao/internal/worker"
)

const (
	defaultRefundInterval = 2 * time.Second
	defaultRefundBatch    = 50
)

type RefundWorker struct {
	processor RefundDueProcessor
	batch     int
	poller    *worker.Poller
}

type RefundDueProcessor interface {
	ProcessDue(ctx context.Context, limit int) error
}

func NewRefundWorker(processor RefundDueProcessor, interval time.Duration, batch int) *RefundWorker {
	if interval <= 0 {
		interval = defaultRefundInterval
	}
	if batch <= 0 {
		batch = defaultRefundBatch
	}
	w := &RefundWorker{processor: processor, batch: batch}
	if processor != nil {
		w.poller = worker.New(interval, w.process)
	}
	return w
}

func (w *RefundWorker) Start(parent context.Context) {
	if w == nil || w.poller == nil {
		return
	}
	w.poller.Start(parent)
}

func (w *RefundWorker) Stop() {
	if w == nil || w.poller == nil {
		return
	}
	w.poller.Stop()
}

func (w *RefundWorker) process(ctx context.Context) {
	if err := w.processor.ProcessDue(ctx, w.batch); err != nil {
		slog.ErrorContext(ctx, "process due refunds", "error", err)
	}
}
