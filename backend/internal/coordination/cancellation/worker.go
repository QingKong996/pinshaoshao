package cancellation

import (
	"context"
	"log/slog"
	"time"

	"pinshaoshao/internal/worker"
)

const (
	defaultExpiryInterval = time.Minute
	defaultExpiryBatch    = 100
)

type ExpiryWorker struct {
	service ExpiryService
	batch   int
	poller  *worker.Poller
}

type ExpiryService interface {
	DueOrderIDs(ctx context.Context, limit int) ([]int, error)
	Expire(ctx context.Context, orderID int) error
}

func NewExpiryWorker(service ExpiryService, interval time.Duration, batch int) *ExpiryWorker {
	if interval <= 0 {
		interval = defaultExpiryInterval
	}
	if batch <= 0 {
		batch = defaultExpiryBatch
	}
	w := &ExpiryWorker{
		service: service,
		batch:   batch,
	}
	if service != nil {
		w.poller = worker.New(interval, w.process)
	}
	return w
}

func (w *ExpiryWorker) Start(parent context.Context) {
	if w == nil || w.poller == nil {
		return
	}
	w.poller.Start(parent)
}

func (w *ExpiryWorker) Stop() {
	if w == nil || w.poller == nil {
		return
	}
	w.poller.Stop()
}

func (w *ExpiryWorker) process(ctx context.Context) {
	orderIDs, err := w.service.DueOrderIDs(ctx, w.batch)
	if err != nil {
		slog.ErrorContext(ctx, "list due orders", "error", err)
		return
	}
	for _, orderID := range orderIDs {
		if err := w.service.Expire(ctx, orderID); err != nil {
			slog.ErrorContext(ctx, "expire order", "order_id", orderID, "error", err)
		}
	}
}
