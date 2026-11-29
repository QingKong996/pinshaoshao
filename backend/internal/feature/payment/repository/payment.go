package repository

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"pinshaoshao/internal/database"
	orderapperr "pinshaoshao/internal/feature/order/apperr"
	"pinshaoshao/internal/feature/order/paymentport"
	"pinshaoshao/internal/feature/payment/apperr"
	"pinshaoshao/internal/feature/payment/model"
	"pinshaoshao/internal/outbox"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const paymentColumns = `id, payment_no::text, order_id, provider, provider_transaction_id,
provider_create_attempted_at, status::text, amount_cents, paid_at, created_at, updated_at`

type PaymentOutboxWriter interface {
	Enqueue(ctx context.Context, db database.DBTX, event outbox.Event) error
}

type PaymentRepository struct {
	pool    *pgxpool.Pool
	orders  paymentport.Lifecycle
	refunds *RefundRepository
	outbox  PaymentOutboxWriter
}

func NewPaymentRepository(
	pool *pgxpool.Pool,
	orders paymentport.Lifecycle,
	refunds *RefundRepository,
	outboxWriter PaymentOutboxWriter,
) *PaymentRepository {
	return &PaymentRepository{
		pool:    pool,
		orders:  orders,
		refunds: refunds,
		outbox:  outboxWriter,
	}
}

func (r *PaymentRepository) CreateForOrder(
	ctx context.Context,
	userID int,
	orderID int,
	paymentNo string,
) (*model.Payment, bool, error) {
	var result *model.Payment
	created := false

	err := pgx.BeginTxFunc(ctx, r.pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		target, err := r.orders.LockForPayment(ctx, tx, userID, orderID)
		if err != nil {
			return mapOrderError(err)
		}

		existing, err := getByOrderForUpdate(ctx, tx, orderID)
		if err == nil {
			existing.OrderExpiresAt = target.ExpiresAt
			result = existing
			return nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if target.Expired || target.Status != paymentport.OrderStatusPendingPayment {
			return apperr.ErrOrderNotPayable
		}

		const query = `INSERT INTO payments
    (payment_no, order_id, provider, status, amount_cents)
VALUES ($1::uuid, $2, $3, 'pending', $4)
RETURNING ` + paymentColumns
		createdPayment, err := scanPayment(tx.QueryRow(
			ctx,
			query,
			paymentNo,
			orderID,
			model.ProviderMockPay,
			target.TotalAmountCents,
		))
		if err != nil {
			return fmt.Errorf("insert payment: %w", err)
		}
		createdPayment.OrderExpiresAt = target.ExpiresAt
		result = createdPayment
		created = true
		return nil
	})
	if err != nil {
		return nil, false, fmt.Errorf("repository.CreatePayment: %w", err)
	}
	return result, created, nil
}

func (r *PaymentRepository) GetForUser(
	ctx context.Context,
	userID int,
	paymentNo string,
) (*model.Payment, error) {
	orderID, err := paymentOrderID(ctx, r.pool, paymentNo)
	if err != nil {
		return nil, err
	}

	var result *model.Payment
	err = pgx.BeginTxFunc(ctx, r.pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		target, err := r.orders.LockForPayment(ctx, tx, userID, orderID)
		if err != nil {
			return mapOrderError(err)
		}
		payment, err := getByPaymentNo(ctx, tx, paymentNo, false)
		if err != nil {
			return err
		}
		if payment.OrderID != orderID {
			return apperr.ErrPaymentConflict
		}
		payment.OrderExpiresAt = target.ExpiresAt
		if err := r.attachRefund(ctx, tx, payment); err != nil {
			return err
		}
		result = payment
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("repository.GetPayment: %w", err)
	}
	return result, nil
}

func (r *PaymentRepository) GetForOrder(
	ctx context.Context,
	userID int,
	orderID int,
) (*model.Payment, error) {
	const query = `SELECT ` + paymentColumns + `
FROM payments
WHERE order_id = $1
  AND EXISTS (
      SELECT 1
      FROM orders
      WHERE id = $1 AND user_id = $2
  )`

	payment, err := scanPayment(r.pool.QueryRow(ctx, query, orderID, userID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.ErrPaymentNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("repository.GetPaymentForOrder: %w", err)
	}
	if err := r.attachRefund(ctx, r.pool, payment); err != nil {
		return nil, fmt.Errorf("repository.GetPaymentForOrder: %w", err)
	}
	return payment, nil
}

func (r *PaymentRepository) GetForPayment(
	ctx context.Context,
	userID int,
	paymentNo string,
) (*model.Payment, error) {
	var result *model.Payment

	err := pgx.BeginTxFunc(ctx, r.pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		payment, err := getByPaymentNo(ctx, tx, paymentNo, false)
		if err != nil {
			return err
		}
		target, err := r.orders.LockForPayment(ctx, tx, userID, payment.OrderID)
		if err != nil {
			return mapOrderError(err)
		}
		payment, err = getByPaymentNo(ctx, tx, paymentNo, true)
		if err != nil {
			return err
		}

		switch payment.Status {
		case model.PaymentStatusSucceeded:
			if err := r.attachRefund(ctx, tx, payment); err != nil {
				return err
			}
			result = payment
			return nil
		case model.PaymentStatusClosed:
			return apperr.ErrPaymentClosed
		}
		switch target.Status {
		case paymentport.OrderStatusPendingPayment:
			payment.OrderExpiresAt = target.ExpiresAt
			result = payment
			return nil
		case paymentport.OrderStatusPaid:
			return apperr.ErrPaymentConflict
		default:
			return apperr.ErrOrderNotPayable
		}
	})
	if err != nil {
		return nil, fmt.Errorf("repository.GetPaymentForPayment: %w", err)
	}
	return result, nil
}

func (r *PaymentRepository) MarkProviderCreateAttempted(
	ctx context.Context,
	userID int,
	paymentNo string,
) error {
	return pgx.BeginTxFunc(ctx, r.pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		payment, err := getByPaymentNo(ctx, tx, paymentNo, false)
		if err != nil {
			return err
		}
		target, err := r.orders.LockForPayment(ctx, tx, userID, payment.OrderID)
		if err != nil {
			return mapOrderError(err)
		}
		payment, err = getByPaymentNo(ctx, tx, paymentNo, true)
		if err != nil {
			return err
		}
		if payment.Status == model.PaymentStatusClosed {
			return apperr.ErrPaymentClosed
		}
		if payment.Status != model.PaymentStatusPending {
			return nil
		}
		if target.Expired || target.Status != paymentport.OrderStatusPendingPayment {
			return apperr.ErrOrderNotPayable
		}
		if payment.ProviderCreateAttemptedAt != nil {
			return nil
		}

		// Delay first reconciliation slightly so an in-flight create can complete first.
		const query = `UPDATE payments
SET provider_create_attempted_at = now(),
    reconciliation_next_at = GREATEST(reconciliation_next_at, now() + interval '30 seconds'),
    updated_at = now()
WHERE id = $1 AND status = 'pending'`
		if _, err := tx.Exec(ctx, query, payment.ID); err != nil {
			return fmt.Errorf("mark provider create attempted: %w", err)
		}
		return nil
	})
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

	tag, err := r.pool.Exec(ctx, query, paymentNo, providerTransactionID)
	if err != nil {
		return fmt.Errorf("set provider transaction: %w", err)
	}
	if tag.RowsAffected() == 1 {
		return nil
	}

	var status string
	if err := r.pool.QueryRow(
		ctx,
		`SELECT status::text FROM payments WHERE payment_no = $1::uuid`,
		paymentNo,
	).Scan(&status); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.ErrPaymentNotFound
		}
		return fmt.Errorf("check payment after provider transaction: %w", err)
	}
	if model.PaymentStatus(status) == model.PaymentStatusClosed {
		return apperr.ErrPaymentClosed
	}
	return apperr.ErrPaymentConflict
}

func (r *PaymentRepository) EnqueueProviderClose(
	ctx context.Context,
	paymentNo string,
	providerTransactionID string,
) error {
	if r.outbox == nil {
		return apperr.ErrInternalServer
	}

	var paymentID int64
	if err := r.pool.QueryRow(
		ctx,
		`SELECT id FROM payments WHERE payment_no = $1::uuid`,
		paymentNo,
	).Scan(&paymentID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.ErrPaymentNotFound
		}
		return fmt.Errorf("read payment id for close event: %w", err)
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
	return r.outbox.Enqueue(ctx, r.pool, outbox.Event{
		Key:           "payment.close:" + paymentNo,
		Topic:         outbox.TopicPaymentCloseProvider,
		AggregateType: "payment",
		AggregateID:   paymentID,
		Payload:       payload,
	})
}

func (r *PaymentRepository) ApplyPaidCallback(
	ctx context.Context,
	callback model.PaidCallback,
) (*model.Payment, error) {
	orderID, err := paymentOrderID(ctx, r.pool, callback.PaymentNo)
	if err != nil {
		return nil, err
	}

	var result *model.Payment
	err = pgx.BeginTxFunc(ctx, r.pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		orderStatus, err := r.orders.SettlePayment(ctx, tx, orderID, callback.PaidAt)
		if err != nil {
			return mapOrderError(err)
		}

		payment, err := getByPaymentNo(ctx, tx, callback.PaymentNo, true)
		if err != nil {
			return err
		}
		if payment.OrderID != orderID {
			return apperr.ErrPaymentConflict
		}
		if payment.AmountCents != callback.AmountCents {
			return apperr.ErrPaymentConflict
		}
		if payment.Status == model.PaymentStatusSucceeded {
			if payment.ProviderTransactionID == nil {
				return apperr.ErrPaymentConflict
			}
			if *payment.ProviderTransactionID != callback.ProviderTransactionID {
				if err := r.enqueueDuplicateRefund(ctx, tx, payment, callback); err != nil {
					return err
				}
				result = payment
				return nil
			}
		} else {
			if err := payment.MarkSucceeded(callback.ProviderTransactionID, callback.PaidAt); err != nil {
				return err
			}

			const query = `UPDATE payments
SET provider_transaction_id = $2,
    provider_create_attempted_at = COALESCE(provider_create_attempted_at, now()),
    status = 'succeeded',
    paid_at = $3,
    reconciliation_stopped_at = COALESCE(reconciliation_stopped_at, now()),
    reconciliation_last_error = NULL,
    updated_at = now()
WHERE id = $1 AND status IN ('pending', 'closed')`
			tag, err := tx.Exec(
				ctx,
				query,
				payment.ID,
				payment.ProviderTransactionID,
				payment.PaidAt,
			)
			if err != nil {
				return fmt.Errorf("apply paid callback: %w", err)
			}
			if tag.RowsAffected() != 1 {
				return apperr.ErrPaymentConflict
			}
		}

		if orderStatus == paymentport.OrderStatusCancelled {
			if r.refunds == nil {
				return apperr.ErrInternalServer
			}
			refund, err := r.refunds.EnsureForCancelledPayment(ctx, tx, payment)
			if err != nil {
				return err
			}
			payment.Refund = refund
		}
		result = payment
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("repository.ApplyPaidCallback: %w", err)
	}
	return result, nil
}

func (r *PaymentRepository) enqueueDuplicateRefund(
	ctx context.Context,
	db database.DBTX,
	payment *model.Payment,
	callback model.PaidCallback,
) error {
	if r.outbox == nil {
		return apperr.ErrInternalServer
	}
	refundNo := uuid.NewSHA1(
		uuid.NameSpaceURL,
		[]byte("pinshaoshao:duplicate-refund:"+payment.PaymentNo+":"+callback.ProviderTransactionID),
	).String()
	payload, err := json.Marshal(struct {
		PaymentNo             string `json:"payment_no"`
		ProviderTransactionID string `json:"provider_transaction_id"`
		RefundNo              string `json:"refund_no"`
		AmountCents           int64  `json:"amount_cents"`
		Currency              string `json:"currency"`
	}{
		PaymentNo:             payment.PaymentNo,
		ProviderTransactionID: callback.ProviderTransactionID,
		RefundNo:              refundNo,
		AmountCents:           payment.AmountCents,
		Currency:              model.CurrencyCNY,
	})
	if err != nil {
		return fmt.Errorf("encode duplicate payment refund event: %w", err)
	}
	if err := r.outbox.Enqueue(ctx, db, outbox.Event{
		Key: "payment.refund_duplicate:" +
			payment.PaymentNo + ":" + callback.ProviderTransactionID,
		Topic:         outbox.TopicPaymentRefundDuplicate,
		AggregateType: "payment",
		AggregateID:   payment.ID,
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
) (*model.ProviderCloseTarget, error) {
	const query = `SELECT p.payment_no::text, p.order_id, o.user_id, p.status::text,
       o.status::text, o.created_at, p.amount_cents,
       p.provider_transaction_id, p.provider_create_attempted_at
FROM payments p
JOIN orders o ON o.id = p.order_id
WHERE p.order_id = $1 AND o.user_id = $2`

	return scanProviderCloseTarget(r.pool.QueryRow(ctx, query, orderID, userID))
}

func (r *PaymentRepository) GetProviderCloseTarget(
	ctx context.Context,
	orderID int,
) (*model.ProviderCloseTarget, error) {
	const query = `SELECT p.payment_no::text, p.order_id, o.user_id, p.status::text,
       o.status::text, o.created_at, p.amount_cents,
       p.provider_transaction_id, p.provider_create_attempted_at
FROM payments p
JOIN orders o ON o.id = p.order_id
WHERE p.order_id = $1`

	return scanProviderCloseTarget(r.pool.QueryRow(ctx, query, orderID))
}

func scanProviderCloseTarget(row rowScanner) (*model.ProviderCloseTarget, error) {
	var target model.ProviderCloseTarget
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
	target.Status = model.PaymentStatus(status)
	return &target, nil
}

func (r *PaymentRepository) attachRefund(
	ctx context.Context,
	db database.DBTX,
	payment *model.Payment,
) error {
	if r.refunds == nil {
		return nil
	}
	refund, err := r.refunds.GetByPayment(ctx, db, payment.ID)
	if err != nil {
		return err
	}
	payment.Refund = refund
	return nil
}

func (r *PaymentRepository) CloseForOrder(
	ctx context.Context,
	db database.DBTX,
	orderID int,
	stopReconciliation bool,
) (*paymentport.CloseResult, error) {
	payment, err := getByOrderForUpdate(ctx, db, orderID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("close payment for order: %w", err)
	}

	result := &paymentport.CloseResult{
		PaymentID:               payment.ID,
		PaymentNo:               payment.PaymentNo,
		ProviderTransactionID:   payment.ProviderTransactionID,
		ProviderCreateAttempted: payment.ProviderCreateAttemptedAt != nil,
	}
	stopReconciliation = stopReconciliation ||
		(payment.ProviderTransactionID == nil && payment.ProviderCreateAttemptedAt == nil)

	switch payment.Status {
	case model.PaymentStatusClosed:
		if stopReconciliation {
			if _, err := db.Exec(
				ctx,
				`UPDATE payments
SET reconciliation_stopped_at = COALESCE(reconciliation_stopped_at, now()),
    reconciliation_last_error = NULL,
    updated_at = now()
WHERE id = $1 AND status = 'closed' AND reconciliation_stopped_at IS NULL`,
				payment.ID,
			); err != nil {
				return nil, fmt.Errorf("stop closed payment reconciliation: %w", err)
			}
		}
		result.Closed = true
		return result, nil
	case model.PaymentStatusSucceeded:
		result.AlreadySettled = true
		return result, nil
	}

	if err := payment.MarkClosed(time.Now()); err != nil {
		return nil, err
	}
	const query = `UPDATE payments
SET status = 'closed',
    reconciliation_stopped_at = CASE
        WHEN $3 THEN COALESCE(reconciliation_stopped_at, now())
        ELSE reconciliation_stopped_at
    END,
    reconciliation_last_error = CASE
        WHEN $3 THEN NULL
        ELSE reconciliation_last_error
    END,
    updated_at = $2
WHERE id = $1 AND status = 'pending'`
	tag, err := db.Exec(ctx, query, payment.ID, payment.UpdatedAt, stopReconciliation)
	if err != nil {
		return nil, fmt.Errorf("close payment for order: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return nil, apperr.ErrPaymentConflict
	}
	result.Closed = true
	result.Transitioned = true
	return result, nil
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
    reconciliation_last_error = NULL,
    updated_at = now()
WHERE payment_no = $1::uuid
  AND status IN ('pending', 'closed')
  AND (provider_transaction_id IS NULL OR provider_transaction_id = $2)`
	tag, err := r.pool.Exec(ctx, query, paymentNo, providerTransactionID)
	if err != nil {
		return fmt.Errorf("prepare late payment: %w", err)
	}
	if tag.RowsAffected() == 1 {
		return nil
	}

	var status string
	var existingProviderTransactionID *string
	if err := r.pool.QueryRow(
		ctx,
		`SELECT status::text, provider_transaction_id
FROM payments
WHERE payment_no = $1::uuid`,
		paymentNo,
	).Scan(&status, &existingProviderTransactionID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.ErrPaymentNotFound
		}
		return fmt.Errorf("check payment after late payment preparation: %w", err)
	}
	if model.PaymentStatus(status) == model.PaymentStatusSucceeded &&
		existingProviderTransactionID != nil &&
		*existingProviderTransactionID == providerTransactionID {
		return nil
	}
	return apperr.ErrPaymentConflict
}

func paymentOrderID(ctx context.Context, db database.DBTX, paymentNo string) (int, error) {
	var orderID int
	if err := db.QueryRow(
		ctx,
		`SELECT order_id FROM payments WHERE payment_no = $1::uuid`,
		paymentNo,
	).Scan(&orderID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, apperr.ErrPaymentNotFound
		}
		return 0, fmt.Errorf("read payment order: %w", err)
	}
	return orderID, nil
}

func getByOrderForUpdate(
	ctx context.Context,
	db database.DBTX,
	orderID int,
) (*model.Payment, error) {
	const query = `SELECT ` + paymentColumns + ` FROM payments WHERE order_id = $1 FOR UPDATE`
	return scanPayment(db.QueryRow(ctx, query, orderID))
}

func getByPaymentNo(
	ctx context.Context,
	db database.DBTX,
	paymentNo string,
	forUpdate bool,
) (*model.Payment, error) {
	query := `SELECT ` + paymentColumns + ` FROM payments WHERE payment_no = $1::uuid`
	if forUpdate {
		query += ` FOR UPDATE`
	}

	payment, err := scanPayment(db.QueryRow(ctx, query, paymentNo))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, apperr.ErrPaymentNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("get payment: %w", err)
	}
	return payment, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanPayment(row rowScanner) (*model.Payment, error) {
	var payment model.Payment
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
	); err != nil {
		return nil, err
	}
	payment.Status = model.PaymentStatus(status)
	return &payment, nil
}

func mapOrderError(err error) error {
	switch {
	case errors.Is(err, orderapperr.ErrOrderNotFound):
		return apperr.ErrOrderNotFound
	default:
		return err
	}
}
