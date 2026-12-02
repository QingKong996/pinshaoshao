package outbox

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"pinshaoshao/internal/worker"
)

const (
	defaultPollInterval = time.Second
	defaultBatchSize    = 50
	defaultLease        = 30 * time.Second
	defaultMaxAttempts  = 10
	maxBackoff          = 5 * time.Minute
)

type WorkerConfig struct {
	PollInterval time.Duration
	BatchSize    int
	Lease        time.Duration
	MaxAttempts  int
}

type WorkerRepository interface {
	Claim(ctx context.Context, limit int, lease time.Duration) ([]Event, error)
	MarkPublished(ctx context.Context, eventID int64, attempts int) error
	MarkFailed(
		ctx context.Context,
		eventID int64,
		attempts int,
		maxAttempts int,
		availableAt time.Time,
		cause string,
		permanent bool,
	) (dead bool, err error)
}

type Worker struct {
	repository  WorkerRepository
	handlers    map[string]Handler
	batchSize   int
	lease       time.Duration
	maxAttempts int
	poller      *worker.Poller
}

func NewWorker(repository WorkerRepository, handlers map[string]Handler, config WorkerConfig) *Worker {
	if config.PollInterval <= 0 {
		config.PollInterval = defaultPollInterval
	}
	if config.BatchSize <= 0 {
		config.BatchSize = defaultBatchSize
	}
	if config.Lease <= 0 {
		config.Lease = defaultLease
	}
	if config.MaxAttempts <= 0 {
		config.MaxAttempts = defaultMaxAttempts
	}
	w := &Worker{
		repository:  repository,
		handlers:    handlers,
		batchSize:   config.BatchSize,
		lease:       config.Lease,
		maxAttempts: config.MaxAttempts,
	}
	if repository != nil {
		w.poller = worker.New(config.PollInterval, w.process)
	}
	return w
}

func (w *Worker) Start(parent context.Context) {
	if w == nil || w.poller == nil {
		return
	}
	w.poller.Start(parent)
}

func (w *Worker) Stop() {
	if w == nil || w.poller == nil {
		return
	}
	w.poller.Stop()
}

func (w *Worker) process(ctx context.Context) {
	events, err := w.repository.Claim(ctx, w.batchSize, w.lease)
	if err != nil {
		slog.ErrorContext(ctx, "claim outbox events", "error", err)
		return
	}

	for _, event := range events {
		w.handle(ctx, event)
	}
}

func (w *Worker) handle(ctx context.Context, event Event) {
	handler, ok := w.handlers[event.Topic]
	if !ok {
		err := fmt.Errorf("outbox topic %q has no handler", event.Topic)
		w.fail(ctx, event, err, true)
		return
	}

	if err := handler.Handle(ctx, event); err != nil {
		w.fail(ctx, event, err, IsPermanent(err))
		return
	}
	if err := w.repository.MarkPublished(ctx, event.ID, event.Attempts); err != nil {
		slog.ErrorContext(ctx, "mark outbox event published", "event_id", event.ID, "error", err)
	}
}

func (w *Worker) fail(ctx context.Context, event Event, err error, permanent bool) {
	availableAt := time.Now().Add(backoff(event.Attempts - event.RetryBase))
	dead, markErr := w.repository.MarkFailed(
		ctx,
		event.ID,
		event.Attempts,
		w.maxAttempts,
		availableAt,
		err.Error(),
		permanent,
	)
	if markErr != nil {
		slog.ErrorContext(ctx, "mark outbox event failed", "event_id", event.ID, "error", markErr)
	}

	message := "handle outbox event"
	attrs := []slog.Attr{
		slog.Int64("event_id", event.ID),
		slog.String("topic", event.Topic),
		slog.Int("attempts", event.Attempts),
		slog.Bool("permanent", permanent),
		slog.Any("error", err),
	}
	if dead && markErr == nil {
		message = "outbox event dead-lettered"
		attrs = append(attrs,
			slog.String("alert", "outbox_event_dead"),
			slog.Int64("aggregate_id", event.AggregateID),
		)
	}
	slog.LogAttrs(ctx, slog.LevelError, message, attrs...)
}

func backoff(attempts int) time.Duration {
	if attempts <= 1 {
		return time.Second
	}
	if attempts > 10 {
		return maxBackoff
	}
	delay := time.Second << (attempts - 1)
	if delay > maxBackoff {
		return maxBackoff
	}
	return delay
}
