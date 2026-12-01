package infrastructure

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"pinshaoshao/internal/feature/payment/application"
	"time"

	"pinshaoshao/internal/database"
	"pinshaoshao/internal/feature/payment/domain"

	"pinshaoshao/internal/outbox"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const paymentColumns = `id, payment_no::text, order_id, provider, provider_transaction_id,
provider_create_attempted_at, status::text, amount_cents, paid_at, created_at, updated_at,
(status IN ('pending', 'closed')
 AND (provider_transaction_id IS NOT NULL OR provider_create_attempted_at IS NOT NULL)
 AND reconciliation_stopped_at IS NULL) AS awaiting_provider_result`

type PaymentOutboxWriter interface {
	Enqueue(ctx context.Context, event outbox.Event) error
	RetryDead(ctx context.Context, eventID int64, topic string, aggregateID int64) error
}

type PaymentRepository struct {
	pool    *pgxpool.Pool
	refunds *RefundRepository
	outbox  PaymentOutboxWriter
}

func NewPaymentRepository(
	pool *pgxpool.Pool,
	refunds *RefundRepository,
	outboxWriter PaymentOutboxWriter,
) *PaymentRepository {
	return &PaymentRepository{
		pool:    pool,
		refunds: refunds,
		outbox:  outboxWriter,
	}
}

func (r *PaymentRepository) CreatePending(
	ctx context.Context,
	paymentNo string,
	orderID int,
	amountCents int64,
) (*domain.Payment, error) {
	const query = `INSERT INTO payments
    (payment_no, order_id, provider, status, amount_cents)
VALUES ($1::uuid, $2, $3, 'pending', $4)
RETURNING ` + paymentColumns
	payment, err := scanPayment(database.Conn(ctx, r.pool).QueryRow(
		ctx,
		query,
		paymentNo,
		orderID,
		domain.ProviderMockPay,
		amountCents,
	))
	if err != nil {
		return nil, fmt.Errorf("repository.CreatePayment: %w", err)
	}
	return payment, nil
}

func (r *PaymentRepository) GetForUser(
	ctx context.Context,
	userID int,
	paymentNo string,
) (*domain.Payment, error) {
	const query = `SELECT ` + paymentColumns + `
FROM payments
WHERE payment_no = $1::uuid
  AND EXISTS (
      SELECT 1
      FROM orders
      WHERE id = payments.order_id AND user_id = $2
  )`
	payment, err := scanPayment(database.Conn(ctx, r.pool).QueryRow(ctx, query, paymentNo, userID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrPaymentNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("repository.GetPayment: %w", err)
	}
	if err := r.AttachRefund(ctx, payment); err != nil {
		return nil, err
	}
	return payment, nil
}

func (r *PaymentRepository) GetForOrder(
	ctx context.Context,
	userID int,
	orderID int,
) (*domain.Payment, error) {
	const query = `SELECT ` + paymentColumns + `
FROM payments
WHERE order_id = $1
  AND EXISTS (
      SELECT 1
      FROM orders
      WHERE id = $1 AND user_id = $2
  )`

	payment, err := scanPayment(database.Conn(ctx, r.pool).QueryRow(ctx, query, orderID, userID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrPaymentNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("repository.GetPaymentForOrder: %w", err)
	}
	if err := r.AttachRefund(ctx, payment); err != nil {
		return nil, fmt.Errorf("repository.GetPaymentForOrder: %w", err)
	}
	return payment, nil
}

func (r *PaymentRepository) GetByPaymentNo(
	ctx context.Context,
	paymentNo string,
	forUpdate bool,
) (*domain.Payment, error) {
	return getByPaymentNo(ctx, database.Conn(ctx, r.pool), paymentNo, forUpdate)
}

func (r *PaymentRepository) GetByOrderForUpdate(
	ctx context.Context,
	orderID int,
) (*domain.Payment, error) {
	payment, err := getByOrderForUpdate(ctx, database.Conn(ctx, r.pool), orderID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrPaymentNotFound
	}
	return payment, err
}

func (r *PaymentRepository) MarkProviderCreateAttempted(
	ctx context.Context,
	paymentID int64,
	nextReconciliationAt time.Time,
) error {
	const query = `UPDATE payments
SET provider_create_attempted_at = now(),
    reconciliation_next_at = GREATEST(reconciliation_next_at, $2),
    updated_at = now()
WHERE id = $1 AND status = 'pending'`
	if _, err := database.Conn(ctx, r.pool).Exec(ctx, query, paymentID, nextReconciliationAt.UTC()); err != nil {
		return fmt.Errorf("mark provider create attempted: %w", err)
	}
	return nil
}

func (r *PaymentRepository) SetProviderTransaction(
	ctx context.Context,
	paymentNo string,
	providerTransactionID string,
) error {
	const query = `UPDATE payments
SET provider_transaction_id = $2,
    provider_create_attempted_at = COALESCE(provider_create_attempted_at, now()),
    updated_at = now()
WHERE payment_no = $1::uuid
  AND status IN ('pending', 'succeeded')
  AND (provider_transaction_id IS NULL OR provider_transaction_id = $2)`

	db := database.Conn(ctx, r.pool)
	tag, err := db.Exec(ctx, query, paymentNo, providerTransactionID)
	if err != nil {
		return fmt.Errorf("set provider transaction: %w", err)
	}
	if tag.RowsAffected() == 1 {
		return nil
	}

	var status string
	if err := db.QueryRow(
		ctx,
		`SELECT status::text FROM payments WHERE payment_no = $1::uuid`,
		paymentNo,
	).Scan(&status); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrPaymentNotFound
		}
		return fmt.Errorf("check payment after provider transaction: %w", err)
	}
	if domain.PaymentStatus(status) == domain.PaymentStatusClosed {
		return domain.ErrPaymentClosed
	}
	return domain.ErrPaymentConflict
}

func (r *PaymentRepository) EnqueueProviderClose(
	ctx context.Context,
	paymentNo string,
	providerTransactionID string,
) error {
	if r.outbox == nil {
		return domain.ErrInternalServer
	}

	var paymentID int64
	if err := database.Conn(ctx, r.pool).QueryRow(
		ctx,
		`SELECT id FROM payments WHERE payment_no = $1::uuid`,
		paymentNo,
	).Scan(&paymentID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrPaymentNotFound
		}
		return fmt.Errorf("read payment id for close event: %w", err)
	}

	return r.EnqueueProviderCloseByID(ctx, paymentID, paymentNo, providerTransactionID)
}

func (r *PaymentRepository) EnqueueProviderCloseByID(
	ctx context.Context,
	paymentID int64,
	paymentNo string,
	providerTransactionID string,
) error {
	if r.outbox == nil {
		return domain.ErrInternalServer
	}
	payload, err := json.Marshal(struct {
		PaymentNo             string `json:"payment_no"`
		ProviderTransactionID string `json:"provider_transaction_id"`
	}{
		PaymentNo:             paymentNo,
		ProviderTransactionID: providerTransactionID,
	})
	if err != nil {
		return fmt.Errorf("encode payment close event: %w", err)
	}
	return r.outbox.Enqueue(ctx, outbox.Event{
		Key:           "payment.close:" + paymentNo,
		Topic:         outbox.TopicPaymentCloseProvider,
		AggregateType: "payment",
		AggregateID:   paymentID,
		Payload:       payload,
	})
}

func (r *PaymentRepository) SavePaid(
	ctx context.Context,
	payment *domain.Payment,
) error {
	const query = `UPDATE payments
SET provider_transaction_id = $2,
    provider_create_attempted_at = COALESCE(provider_create_attempted_at, now()),
    status = 'succeeded',
    paid_at = $3,
    reconciliation_stopped_at = COALESCE(reconciliation_stopped_at, now()),
    reconciliation_manual_retry = FALSE,
    reconciliation_last_error = NULL,
    updated_at = now()
WHERE id = $1 AND status IN ('pending', 'closed')`
	tag, err := database.Conn(ctx, r.pool).Exec(
		ctx,
		query,
		payment.ID,
		payment.ProviderTransactionID,
		payment.PaidAt,
	)
	if err != nil {
		return fmt.Errorf("save paid payment: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return domain.ErrPaymentConflict
	}
	return nil
}

func (r *PaymentRepository) EnsureCancelledRefund(
	ctx context.Context,
	payment *domain.Payment,
) (*domain.Refund, error) {
	if r.refunds == nil {
		return nil, domain.ErrInternalServer
	}
	return r.refunds.EnsureForCancelledPayment(ctx, payment)
}

func (r *PaymentRepository) EnqueueDuplicateRefund(
	ctx context.Context,
	refund domain.DuplicateRefund,
) error {
	if r.outbox == nil {
		return domain.ErrInternalServer
	}
	payload, err := json.Marshal(struct {
		PaymentNo             string `json:"payment_no"`
		ProviderTransactionID string `json:"provider_transaction_id"`
		RefundNo              string `json:"refund_no"`
		AmountCents           int64  `json:"amount_cents"`
		Currency              string `json:"currency"`
	}{
		PaymentNo:             refund.PaymentNo,
		ProviderTransactionID: refund.ProviderTransactionID,
		RefundNo:              refund.RefundNo,
		AmountCents:           refund.AmountCents,
		Currency:              refund.Currency,
	})
	if err != nil {
		return fmt.Errorf("encode duplicate payment refund event: %w", err)
	}
	if err := r.outbox.Enqueue(ctx, outbox.Event{
		Key: "payment.refund_duplicate:" +
			refund.PaymentNo + ":" + refund.ProviderTransactionID,
		Topic:         outbox.TopicPaymentRefundDuplicate,
		AggregateType: "payment",
		AggregateID:   refund.PaymentID,
		Payload:       payload,
	}); err != nil {
		return fmt.Errorf("enqueue duplicate payment refund: %w", err)
	}
	return nil
}

func (r *PaymentRepository) GetProviderCloseTargetForUser(
	ctx context.Context,
	userID int,
	orderID int,
) (*application.ProviderCloseTarget, error) {
	const query = `SELECT p.payment_no::text, p.order_id, o.user_id, p.status::text,
       o.status::text, o.created_at, p.amount_cents,
       p.provider_transaction_id, p.provider_create_attempted_at
FROM payments p
JOIN orders o ON o.id = p.order_id
WHERE p.order_id = $1 AND o.user_id = $2`

	return scanProviderCloseTarget(database.Conn(ctx, r.pool).QueryRow(ctx, query, orderID, userID))
}

func (r *PaymentRepository) GetProviderCloseTarget(
	ctx context.Context,
	orderID int,
) (*application.ProviderCloseTarget, error) {
	const query = `SELECT p.payment_no::text, p.order_id, o.user_id, p.status::text,
       o.status::text, o.created_at, p.amount_cents,
       p.provider_transaction_id, p.provider_create_attempted_at
FROM payments p
JOIN orders o ON o.id = p.order_id
WHERE p.order_id = $1`

	return scanProviderCloseTarget(database.Conn(ctx, r.pool).QueryRow(ctx, query, orderID))
}

func scanProviderCloseTarget(row rowScanner) (*application.ProviderCloseTarget, error) {
	var target application.ProviderCloseTarget
	var status string
	if err := row.Scan(
		&target.PaymentNo,
		&target.OrderID,
		&target.UserID,
		&status,
		&target.OrderStatus,
		&target.OrderCreatedAt,
		&target.AmountCents,
		&target.ProviderTransactionID,
		&target.ProviderCreateAttemptedAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("load provider close target: %w", err)
	}
	target.Status = domain.PaymentStatus(status)
	return &target, nil
}

func (r *PaymentRepository) AttachRefund(
	ctx context.Context,
	payment *domain.Payment,
) error {
	if r.refunds == nil {
		return nil
	}
	refund, err := r.refunds.GetByPayment(ctx, payment.ID)
	if err != nil {
		return err
	}
	payment.Refund = refund
	return nil
}

func (r *PaymentRepository) SaveClosed(
	ctx context.Context,
	payment *domain.Payment,
	stopReconciliation bool,
) error {
	const query = `UPDATE payments
SET status = 'closed',
    reconciliation_stopped_at = CASE
        WHEN $3 THEN COALESCE(reconciliation_stopped_at, now())
        ELSE reconciliation_stopped_at
    END,
    reconciliation_manual_retry = CASE
        WHEN $3 THEN FALSE
        ELSE reconciliation_manual_retry
    END,
    reconciliation_last_error = CASE
        WHEN $3 THEN NULL
        ELSE reconciliation_last_error
    END,
    updated_at = $2
WHERE id = $1 AND status IN ('pending', 'closed')`
	tag, err := database.Conn(ctx, r.pool).Exec(ctx, query, payment.ID, payment.UpdatedAt, stopReconciliation)
	if err != nil {
		return fmt.Errorf("save closed payment: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return domain.ErrPaymentConflict
	}
	return nil
}

func (r *PaymentRepository) PrepareLatePayment(
	ctx context.Context,
	paymentNo string,
	providerTransactionID string,
) error {
	const query = `UPDATE payments
SET provider_transaction_id = $2,
    provider_create_attempted_at = COALESCE(provider_create_attempted_at, now()),
    reconciliation_stopped_at = NULL,
    reconciliation_next_at = now(),
    reconciliation_attempts = 0,
    reconciliation_manual_retry = FALSE,
    reconciliation_last_error = NULL,
    updated_at = now()
WHERE payment_no = $1::uuid
  AND status IN ('pending', 'closed')
  AND (provider_transaction_id IS NULL OR provider_transaction_id = $2)`
	db := database.Conn(ctx, r.pool)
	tag, err := db.Exec(ctx, query, paymentNo, providerTransactionID)
	if err != nil {
		return fmt.Errorf("prepare late payment: %w", err)
	}
	if tag.RowsAffected() == 1 {
		return nil
	}

	var status string
	var existingProviderTransactionID *string
	if err := db.QueryRow(
		ctx,
		`SELECT status::text, provider_transaction_id
FROM payments
WHERE payment_no = $1::uuid`,
		paymentNo,
	).Scan(&status, &existingProviderTransactionID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return domain.ErrPaymentNotFound
		}
		return fmt.Errorf("check payment after late payment preparation: %w", err)
	}
	if domain.PaymentStatus(status) == domain.PaymentStatusSucceeded &&
		existingProviderTransactionID != nil &&
		*existingProviderTransactionID == providerTransactionID {
		return nil
	}
	return domain.ErrPaymentConflict
}

func getByOrderForUpdate(
	ctx context.Context,
	db database.DBTX,
	orderID int,
) (*domain.Payment, error) {
	const query = `SELECT ` + paymentColumns + ` FROM payments WHERE order_id = $1 FOR UPDATE`
	return scanPayment(db.QueryRow(ctx, query, orderID))
}

func getByPaymentNo(
	ctx context.Context,
	db database.DBTX,
	paymentNo string,
	forUpdate bool,
) (*domain.Payment, error) {
	query := `SELECT ` + paymentColumns + ` FROM payments WHERE payment_no = $1::uuid`
	if forUpdate {
		query += ` FOR UPDATE`
	}

	payment, err := scanPayment(db.QueryRow(ctx, query, paymentNo))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrPaymentNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get payment: %w", err)
	}
	return payment, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanPayment(row rowScanner) (*domain.Payment, error) {
	var payment domain.Payment
	var status string
	if err := row.Scan(
		&payment.ID,
		&payment.PaymentNo,
		&payment.OrderID,
		&payment.Provider,
		&payment.ProviderTransactionID,
		&payment.ProviderCreateAttemptedAt,
		&status,
		&payment.AmountCents,
		&payment.PaidAt,
		&payment.CreatedAt,
		&payment.UpdatedAt,
		&payment.AwaitingProviderResult,
	); err != nil {
		return nil, err
	}
	payment.Status = domain.PaymentStatus(status)
	return &payment, nil
}
