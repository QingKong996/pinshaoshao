package outbox

import (
	"context"
	"errors"
	"fmt"

	"pinshaoshao/internal/database"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrInvalidEvent      = errors.New("invalid outbox event")
	ErrEventNotFound     = errors.New("outbox event not found")
	ErrEventNotRetryable = errors.New("outbox event is not retryable")
)

type Writer struct {
	pool *pgxpool.Pool
}

func NewWriter(pool *pgxpool.Pool) *Writer {
	return &Writer{pool: pool}
}

func (w *Writer) Enqueue(ctx context.Context, event Event) error {
	if event.Key == "" || event.Topic == "" || event.AggregateType == "" ||
		event.AggregateID <= 0 || len(event.Payload) == 0 {
		return ErrInvalidEvent
	}

	const query = `INSERT INTO outbox_events
    (event_key, topic, aggregate_type, aggregate_id, payload)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (event_key) DO NOTHING`
	if _, err := database.Conn(ctx, w.pool).Exec(
		ctx,
		query,
		event.Key,
		event.Topic,
		event.AggregateType,
		event.AggregateID,
		event.Payload,
	); err != nil {
		return fmt.Errorf("enqueue outbox event: %w", err)
	}
	return nil
}

func (w *Writer) RetryDead(ctx context.Context, eventID int64, topic string, aggregateID int64) error {
	const query = `UPDATE outbox_events
SET status = 'pending', retry_base = attempts, available_at = now(),
    locked_until = NULL, last_error = NULL, updated_at = now()
WHERE id = $1 AND topic = $2 AND aggregate_id = $3 AND status = 'dead'`
	db := database.Conn(ctx, w.pool)
	tag, err := db.Exec(ctx, query, eventID, topic, aggregateID)
	if err != nil {
		return fmt.Errorf("retry dead outbox event: %w", err)
	}
	if tag.RowsAffected() == 1 {
		return nil
	}

	var status string
	err = db.QueryRow(ctx, `SELECT status FROM outbox_events WHERE id = $1 AND topic = $2 AND aggregate_id = $3`,
		eventID, topic, aggregateID,
	).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrEventNotFound
	}
	if err != nil {
		return fmt.Errorf("read outbox event status before retry: %w", err)
	}
	if status == "pending" || status == "processing" {
		return nil
	}
	return ErrEventNotRetryable
}
