package infrastructure

import (
	"context"
	"errors"
	"fmt"
	"pinshaoshao/internal/feature/payment/application"
	"strings"
	"time"

	"pinshaoshao/internal/feature/payment/domain"

	"github.com/jackc/pgx/v5"
)

func (r *PaymentRepository) ClaimReconciliationForOrder(
	ctx context.Context,
	userID int,
	orderID int,
	lease time.Duration,
) (*application.ReconciliationTarget, error) {
	const query = `
WITH due AS (
    SELECT p.id
    FROM payments p
    JOIN orders o ON o.id = p.order_id
    WHERE p.order_id = $1
      AND o.user_id = $2
      AND o.status IN ('pending_payment', 'cancelled')
      AND p.status IN ('pending', 'closed')
      AND (p.provider_transaction_id IS NOT NULL OR p.provider_create_attempted_at IS NOT NULL)
      AND p.reconciliation_stopped_at IS NULL
      AND p.reconciliation_next_at <= now()
    FOR UPDATE OF p SKIP LOCKED
),
claimed AS (
    UPDATE payments p
    SET reconciliation_next_at = now() + make_interval(secs => $3),
        reconciliation_attempts = reconciliation_attempts + 1,
        reconciliation_last_error = NULL,
        updated_at = now()
    FROM due
    WHERE p.id = due.id
    RETURNING p.payment_no, p.order_id, COALESCE(p.provider_transaction_id, '') AS provider_transaction_id,
              p.provider_create_attempted_at, p.status, p.amount_cents,
              p.reconciliation_attempts, p.reconciliation_manual_retry, p.created_at
)
SELECT c.payment_no::text, c.order_id, o.user_id, o.status::text,
       c.provider_transaction_id, c.provider_create_attempted_at,
       c.status::text, c.amount_cents, c.reconciliation_attempts,
       c.reconciliation_manual_retry, c.created_at
FROM claimed c
JOIN orders o ON o.id = c.order_id`

	target, err := scanReconciliationTarget(r.pool.QueryRow(
		ctx,
		query,
		orderID,
		userID,
		lease.Seconds(),
	))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("claim order payment reconciliation: %w", err)
	}
	return target, nil
}

func (r *PaymentRepository) ClaimDueReconciliation(
	ctx context.Context,
	lease time.Duration,
) (*application.ReconciliationTarget, error) {
	const query = `
WITH due AS (
    SELECT p.id
    FROM payments p
    JOIN orders o ON o.id = p.order_id
    WHERE o.status IN ('pending_payment', 'cancelled')
      AND p.status IN ('pending', 'closed')
      AND (p.provider_transaction_id IS NOT NULL OR p.provider_create_attempted_at IS NOT NULL)
      AND p.reconciliation_stopped_at IS NULL
      AND p.reconciliation_next_at <= now()
    ORDER BY p.reconciliation_next_at, p.id
    LIMIT 1
    FOR UPDATE OF p SKIP LOCKED
),
claimed AS (
    UPDATE payments p
    SET reconciliation_next_at = now() + make_interval(secs => $1),
        reconciliation_attempts = reconciliation_attempts + 1,
        reconciliation_last_error = NULL,
        updated_at = now()
    FROM due
    WHERE p.id = due.id
    RETURNING p.payment_no, p.order_id, COALESCE(p.provider_transaction_id, '') AS provider_transaction_id,
              p.provider_create_attempted_at, p.status, p.amount_cents,
              p.reconciliation_attempts, p.reconciliation_manual_retry, p.created_at
)
SELECT c.payment_no::text, c.order_id, o.user_id, o.status::text,
       c.provider_transaction_id, c.provider_create_attempted_at,
       c.status::text, c.amount_cents, c.reconciliation_attempts,
       c.reconciliation_manual_retry, c.created_at
FROM claimed c
JOIN orders o ON o.id = c.order_id`

	target, err := scanReconciliationTarget(r.pool.QueryRow(ctx, query, lease.Seconds()))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("claim due payment reconciliation: %w", err)
	}
	return target, nil
}

func (r *PaymentRepository) RescheduleReconciliation(
	ctx context.Context,
	paymentNo string,
	nextAt time.Time,
	lastError string,
) error {
	const query = `UPDATE payments
SET reconciliation_next_at = $2,
    reconciliation_last_error = $3,
    updated_at = now()
WHERE payment_no = $1::uuid
  AND status IN ('pending', 'closed')
  AND reconciliation_stopped_at IS NULL`

	if _, err := r.pool.Exec(
		ctx,
		query,
		paymentNo,
		nextAt.UTC(),
		nullableReconciliationError(lastError),
	); err != nil {
		return fmt.Errorf("reschedule payment reconciliation: %w", err)
	}
	return nil
}

func (r *PaymentRepository) StopReconciliation(
	ctx context.Context,
	paymentNo string,
	lastError string,
) error {
	const query = `UPDATE payments
SET reconciliation_last_error = CASE
        WHEN reconciliation_stopped_at IS NULL THEN $2
        ELSE reconciliation_last_error
    END,
    reconciliation_stopped_at = COALESCE(reconciliation_stopped_at, now()),
    reconciliation_manual_retry = FALSE,
    updated_at = now()
WHERE payment_no = $1::uuid`

	if _, err := r.pool.Exec(
		ctx,
		query,
		paymentNo,
		nullableReconciliationError(lastError),
	); err != nil {
		return fmt.Errorf("stop payment reconciliation: %w", err)
	}
	return nil
}

func (r *PaymentRepository) ResumeReconciliation(
	ctx context.Context,
	paymentNo string,
) error {
	const query = `UPDATE payments
SET reconciliation_stopped_at = NULL,
    reconciliation_next_at = now(),
    reconciliation_attempts = 0,
    reconciliation_manual_retry = TRUE,
    reconciliation_last_error = NULL,
    updated_at = now()
WHERE payment_no = $1::uuid
  AND status IN ('pending', 'closed')
  AND (provider_transaction_id IS NOT NULL OR provider_create_attempted_at IS NOT NULL)`

	tag, err := r.pool.Exec(ctx, query, paymentNo)
	if err != nil {
		return fmt.Errorf("resume payment reconciliation: %w", err)
	}
	if tag.RowsAffected() == 1 {
		return nil
	}

	var status string
	var hasProviderReference bool
	if err := r.pool.QueryRow(
		ctx,
		`SELECT status::text,
                provider_transaction_id IS NOT NULL OR provider_create_attempted_at IS NOT NULL
         FROM payments
         WHERE payment_no = $1::uuid`,
		paymentNo,
	).Scan(&status, &hasProviderReference); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrPaymentNotFound
		}
		return fmt.Errorf("check payment before reconciliation retry: %w", err)
	}
	if !hasProviderReference ||
		(domain.PaymentStatus(status) != domain.PaymentStatusPending &&
			domain.PaymentStatus(status) != domain.PaymentStatusClosed) {
		return domain.ErrPaymentConflict
	}
	return nil
}

func scanReconciliationTarget(row rowScanner) (*application.ReconciliationTarget, error) {
	var target application.ReconciliationTarget
	var status string
	if err := row.Scan(
		&target.PaymentNo,
		&target.OrderID,
		&target.UserID,
		&target.OrderStatus,
		&target.ProviderTransactionID,
		&target.ProviderCreateAttemptedAt,
		&status,
		&target.AmountCents,
		&target.Attempts,
		&target.ManualRetry,
		&target.CreatedAt,
	); err != nil {
		return nil, err
	}
	target.Status = domain.PaymentStatus(status)
	return &target, nil
}

func nullableReconciliationError(value string) any {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}
	return value
}
