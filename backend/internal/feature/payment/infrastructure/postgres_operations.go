package infrastructure

import (
	"context"
	"errors"
	"fmt"

	"pinshaoshao/internal/feature/payment/application"
	"pinshaoshao/internal/feature/payment/domain"
	"pinshaoshao/internal/outbox"

	"github.com/jackc/pgx/v5"
)

func (r *PaymentRepository) RetryRefundForPayment(
	ctx context.Context,
	paymentNo string,
) error {
	if r.refunds == nil {
		return domain.ErrInternalServer
	}
	return r.refunds.RetryFailedForPayment(ctx, paymentNo)
}

func (r *PaymentRepository) RetryDuplicateRefund(ctx context.Context, paymentNo string, eventID int64) error {
	if r.outbox == nil {
		return domain.ErrInternalServer
	}
	payment, err := r.GetByPaymentNo(ctx, paymentNo, false)
	if err != nil {
		return err
	}
	err = r.outbox.RetryDead(ctx, eventID, outbox.TopicPaymentRefundDuplicate, payment.ID)
	switch {
	case errors.Is(err, outbox.ErrEventNotFound):
		return domain.ErrRefundNotFound
	case errors.Is(err, outbox.ErrEventNotRetryable):
		return domain.ErrPaymentConflict
	default:
		return err
	}
}

func (repository *PaymentRepository) ListDeadDuplicateRefunds(
	ctx context.Context,
	page int,
	pageSize int,
) ([]application.DeadDuplicateRefund, int64, error) {
	const countQuery = `SELECT COUNT(*) FROM outbox_events WHERE topic = $1 AND status = 'dead'`
	const listQuery = `SELECT events.id,
    COALESCE(payments.payment_no::text, events.payload->>'payment_no', ''),
    COALESCE(events.payload->>'refund_no', ''),
    COALESCE(events.payload->>'provider_transaction_id', ''),
    events.attempts, COALESCE(events.last_error, ''), events.updated_at
FROM outbox_events AS events
LEFT JOIN payments ON payments.id = events.aggregate_id AND events.aggregate_type = 'payment'
WHERE events.topic = $1 AND events.status = 'dead'
ORDER BY events.updated_at DESC, events.id DESC
LIMIT $2 OFFSET $3`

	var refunds []application.DeadDuplicateRefund
	var total int64
	topic := outbox.TopicPaymentRefundDuplicate
	err := pgx.BeginTxFunc(ctx, repository.pool, pgx.TxOptions{
		IsoLevel:   pgx.RepeatableRead,
		AccessMode: pgx.ReadOnly,
	}, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, countQuery, topic).Scan(&total); err != nil {
			return fmt.Errorf("count dead duplicate refunds: %w", err)
		}
		rows, err := tx.Query(ctx, listQuery, topic, pageSize, (page-1)*pageSize)
		if err != nil {
			return err
		}
		refunds, err = pgx.CollectRows(rows, pgx.RowToStructByPos[application.DeadDuplicateRefund])
		return err
	})
	if err != nil {
		return nil, 0, fmt.Errorf("list dead duplicate refunds: %w", err)
	}
	return refunds, total, nil
}
