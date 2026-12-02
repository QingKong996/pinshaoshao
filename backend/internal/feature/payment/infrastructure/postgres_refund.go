package infrastructure

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"pinshaoshao/internal/database"
	"pinshaoshao/internal/feature/payment/domain"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const refundColumns = `id, refund_no::text, payment_id, amount_cents, reason,
status::text, provider_refund_no, refunded_at, failed_at, last_error,
attempts, next_attempt_at, retry_stopped_at, created_at, updated_at`

type RefundRepository struct {
	pool *pgxpool.Pool
}

func NewRefundRepository(pool *pgxpool.Pool) *RefundRepository {
	return &RefundRepository{pool: pool}
}

func (r *RefundRepository) EnsureForCancelledPayment(
	ctx context.Context,
	payment *domain.Payment,
) (*domain.Refund, error) {
	const query = `INSERT INTO refunds (refund_no, payment_id, amount_cents, reason)
VALUES ($1::uuid, $2, $3, $4)
ON CONFLICT (payment_id) DO NOTHING
RETURNING ` + refundColumns

	db := database.Conn(ctx, r.pool)
	refund, err := scanRefund(db.QueryRow(
		ctx,
		query,
		uuid.NewString(),
		payment.ID,
		payment.AmountCents,
		domain.RefundReasonOrderCancelled,
	))
	if errors.Is(err, pgx.ErrNoRows) {
		refund, err = r.getByPaymentID(ctx, db, payment.ID)
	}
	if err != nil {
		return nil, fmt.Errorf("create refund for cancelled payment: %w", err)
	}
	if refund == nil {
		return nil, domain.ErrRefundNotFound
	}
	refund.PaymentNo = payment.PaymentNo
	refund.ProviderTransactionID = payment.ProviderTransactionID
	return refund, nil
}

func (r *RefundRepository) GetByPayment(
	ctx context.Context,
	paymentID int64,
) (*domain.Refund, error) {
	refund, err := r.getByPaymentID(ctx, database.Conn(ctx, r.pool), paymentID)
	if err != nil {
		return nil, fmt.Errorf("get refund by payment: %w", err)
	}
	return refund, nil
}

func (r *RefundRepository) ClaimDue(
	ctx context.Context,
	lease time.Duration,
) (*domain.Refund, error) {
	const query = `
WITH due AS (
    SELECT r.id
    FROM refunds r
    WHERE r.status = 'pending' AND r.retry_stopped_at IS NULL
      AND r.next_attempt_at <= now()
    ORDER BY r.next_attempt_at, r.id
    LIMIT 1
    FOR UPDATE OF r SKIP LOCKED
),
claimed AS (
    UPDATE refunds r
    SET next_attempt_at = now() + make_interval(secs => $1),
        attempts = r.attempts + 1,
        updated_at = now()
    FROM due
    WHERE r.id = due.id
    RETURNING r.id, r.refund_no, r.payment_id, r.amount_cents, r.reason,
              r.status, r.provider_refund_no, r.refunded_at, r.failed_at,
              r.last_error, r.attempts, r.next_attempt_at, r.retry_stopped_at, r.created_at, r.updated_at
)
SELECT c.id, c.refund_no::text, c.payment_id, c.amount_cents, c.reason,
       c.status::text, c.provider_refund_no, c.refunded_at, c.failed_at,
       c.last_error, c.attempts, c.next_attempt_at, c.retry_stopped_at, c.created_at, c.updated_at,
       p.payment_no::text, p.provider_transaction_id
FROM claimed c
JOIN payments p ON p.id = c.payment_id`

	var refund domain.Refund
	var status string
	if err := r.pool.QueryRow(ctx, query, lease.Seconds()).Scan(
		&refund.ID,
		&refund.RefundNo,
		&refund.PaymentID,
		&refund.AmountCents,
		&refund.Reason,
		&status,
		&refund.ProviderRefundNo,
		&refund.RefundedAt,
		&refund.FailedAt,
		&refund.LastError,
		&refund.Attempts,
		&refund.NextAttemptAt,
		&refund.RetryStoppedAt,
		&refund.CreatedAt,
		&refund.UpdatedAt,
		&refund.PaymentNo,
		&refund.ProviderTransactionID,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("claim due refund: %w", err)
	}
	refund.Status = domain.RefundStatus(status)
	return &refund, nil
}

func (r *RefundRepository) Reschedule(
	ctx context.Context,
	refundNo string,
	claimedUntil time.Time,
	nextAt time.Time,
	lastError string,
	stop bool,
) (bool, error) {
	const query = `UPDATE refunds
SET next_attempt_at = $3,
    last_error = $4,
    retry_stopped_at = CASE WHEN $5 THEN now() ELSE NULL END,
    updated_at = now()
WHERE refund_no = $1::uuid AND status = 'pending'
  AND retry_stopped_at IS NULL AND next_attempt_at = $2`

	tag, err := r.pool.Exec(
		ctx,
		query,
		refundNo,
		claimedUntil.UTC(),
		nextAt.UTC(),
		nullableRefundError(lastError),
		stop,
	)
	if err != nil {
		return false, fmt.Errorf("reschedule refund: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

func (r *RefundRepository) MarkSucceeded(
	ctx context.Context,
	refundNo string,
	providerRefundNo string,
	refundedAt time.Time,
) error {
	const query = `UPDATE refunds
SET status = 'succeeded',
    provider_refund_no = $2,
    refunded_at = $3,
    failed_at = NULL,
    retry_stopped_at = NULL,
    last_error = NULL,
    updated_at = now()
WHERE refund_no = $1::uuid
  AND status = 'pending'`
	tag, err := r.pool.Exec(ctx, query, refundNo, providerRefundNo, refundedAt.UTC())
	if err != nil {
		return fmt.Errorf("mark refund succeeded: %w", err)
	}
	if tag.RowsAffected() == 1 {
		return nil
	}

	var status string
	var storedProviderRefundNo *string
	if err := r.pool.QueryRow(
		ctx,
		`SELECT status::text, provider_refund_no FROM refunds WHERE refund_no = $1::uuid`,
		refundNo,
	).Scan(&status, &storedProviderRefundNo); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrRefundNotFound
		}
		return fmt.Errorf("check refund after success: %w", err)
	}
	if domain.RefundStatus(status) == domain.RefundStatusSucceeded &&
		storedProviderRefundNo != nil &&
		*storedProviderRefundNo == providerRefundNo {
		return nil
	}
	return domain.ErrPaymentConflict
}

func (r *RefundRepository) MarkFailed(
	ctx context.Context,
	refundNo string,
	claimedUntil time.Time,
	cause string,
) (bool, error) {
	const query = `UPDATE refunds
SET status = 'failed',
    failed_at = now(),
    last_error = $2,
    updated_at = now()
WHERE refund_no = $1::uuid AND status = 'pending'
  AND retry_stopped_at IS NULL AND next_attempt_at = $3`
	tag, err := r.pool.Exec(ctx, query, refundNo, cause, claimedUntil.UTC())
	if err != nil {
		return false, fmt.Errorf("mark refund failed: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

func (r *RefundRepository) RetryFailed(
	ctx context.Context,
	refundNo string,
) error {
	const query = `UPDATE refunds
SET status = 'pending',
    failed_at = NULL,
    last_error = NULL,
    retry_stopped_at = NULL,
    attempts = 0,
    next_attempt_at = now(),
    updated_at = now()
WHERE refund_no = $1::uuid AND (status = 'failed' OR retry_stopped_at IS NOT NULL)`

	tag, err := r.pool.Exec(ctx, query, refundNo)
	if err != nil {
		return fmt.Errorf("retry failed refund: %w", err)
	}
	if tag.RowsAffected() == 1 {
		return nil
	}

	var status string
	if err := r.pool.QueryRow(
		ctx,
		`SELECT status::text FROM refunds WHERE refund_no = $1::uuid`,
		refundNo,
	).Scan(&status); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrRefundNotFound
		}
		return fmt.Errorf("check refund before retry: %w", err)
	}
	if domain.RefundStatus(status) == domain.RefundStatusPending {
		return nil
	}
	return domain.ErrPaymentConflict
}

func (r *RefundRepository) RetryFailedForPayment(
	ctx context.Context,
	paymentNo string,
) error {
	const query = `UPDATE refunds r
SET status = 'pending',
    failed_at = NULL,
    last_error = NULL,
    retry_stopped_at = NULL,
    attempts = 0,
    next_attempt_at = now(),
    updated_at = now()
FROM payments p
WHERE r.payment_id = p.id
  AND p.payment_no = $1::uuid
  AND (r.status = 'failed' OR r.retry_stopped_at IS NOT NULL)`

	tag, err := r.pool.Exec(ctx, query, paymentNo)
	if err != nil {
		return fmt.Errorf("retry failed refund for payment: %w", err)
	}
	if tag.RowsAffected() == 1 {
		return nil
	}

	var status string
	err = r.pool.QueryRow(
		ctx,
		`SELECT r.status::text
         FROM refunds r
         JOIN payments p ON p.id = r.payment_id
         WHERE p.payment_no = $1::uuid`,
		paymentNo,
	).Scan(&status)
	if errors.Is(err, pgx.ErrNoRows) {
		var paymentExists bool
		if err := r.pool.QueryRow(
			ctx,
			`SELECT EXISTS (SELECT 1 FROM payments WHERE payment_no = $1::uuid)`,
			paymentNo,
		).Scan(&paymentExists); err != nil {
			return fmt.Errorf("check payment before refund retry: %w", err)
		}
		if paymentExists {
			return domain.ErrRefundNotFound
		}
		return domain.ErrPaymentNotFound
	}
	if err != nil {
		return fmt.Errorf("check refund before retry: %w", err)
	}
	if domain.RefundStatus(status) == domain.RefundStatusPending {
		return nil
	}
	return domain.ErrPaymentConflict
}

func (r *RefundRepository) getByPaymentID(
	ctx context.Context,
	db database.DBTX,
	paymentID int64,
) (*domain.Refund, error) {
	const query = `SELECT ` + refundColumns + ` FROM refunds WHERE payment_id = $1`
	refund, err := scanRefund(db.QueryRow(ctx, query, paymentID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return refund, nil
}

func scanRefund(row rowScanner) (*domain.Refund, error) {
	var refund domain.Refund
	var status string
	if err := row.Scan(
		&refund.ID,
		&refund.RefundNo,
		&refund.PaymentID,
		&refund.AmountCents,
		&refund.Reason,
		&status,
		&refund.ProviderRefundNo,
		&refund.RefundedAt,
		&refund.FailedAt,
		&refund.LastError,
		&refund.Attempts,
		&refund.NextAttemptAt,
		&refund.RetryStoppedAt,
		&refund.CreatedAt,
		&refund.UpdatedAt,
	); err != nil {
		return nil, err
	}
	refund.Status = domain.RefundStatus(status)
	return &refund, nil
}

func nullableRefundError(value string) any {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	return value
}
