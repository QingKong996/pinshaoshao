package infrastructure

import (
	"context"
	"errors"
	"fmt"
	"time"

	cancelport "pinshaoshao/internal/coordination/cancellation/port"
	"pinshaoshao/internal/database"
	"pinshaoshao/internal/feature/order/application"
	"pinshaoshao/internal/feature/order/domain"

	"github.com/jackc/pgx/v5"
)

func (r *OrderRepository) LockForCancel(
	ctx context.Context,
	userID int,
	orderID int,
) (*application.CancellationOrder, error) {
	tx, err := database.RequireTx(ctx)
	if err != nil {
		return nil, err
	}
	const query = `SELECT id, status::text
FROM orders
WHERE id = $1 AND user_id = $2
FOR UPDATE`
	target, err := lockCancelTarget(ctx, tx, query, orderID, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrOrderNotFound
	}
	return target, err
}

func (r *OrderRepository) LockDueForCancel(
	ctx context.Context,
	orderID int,
	dueBefore time.Time,
) (*application.CancellationOrder, error) {
	tx, err := database.RequireTx(ctx)
	if err != nil {
		return nil, err
	}
	const query = `SELECT id, status::text
FROM orders
WHERE id = $1
  AND status = 'pending_payment'
  AND created_at <= $2
FOR UPDATE`
	target, err := lockCancelTarget(ctx, tx, query, orderID, dueBefore.UTC())
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return target, err
}

func lockCancelTarget(
	ctx context.Context,
	db database.DBTX,
	query string,
	args ...any,
) (*application.CancellationOrder, error) {
	var target application.CancellationOrder
	var status string
	if err := db.QueryRow(ctx, query, args...).Scan(
		&target.ID,
		&status,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, pgx.ErrNoRows
		}
		return nil, fmt.Errorf("lock order for cancellation: %w", err)
	}
	target.Status = domain.OrderStatus(status)

	items, err := cancellationItems(ctx, db, target.ID)
	if err != nil {
		return nil, err
	}
	target.Items = items
	return &target, nil
}

func cancellationItems(
	ctx context.Context,
	db database.DBTX,
	orderID int,
) ([]cancelport.ReservationItem, error) {
	const query = `SELECT ois.sku_id, SUM(ois.quantity)::int
FROM order_item_snapshots ois
JOIN sub_orders so ON so.id = ois.sub_order_id
WHERE so.order_id = $1
GROUP BY ois.sku_id
ORDER BY ois.sku_id`

	rows, err := db.Query(ctx, query, orderID)
	if err != nil {
		return nil, fmt.Errorf("load order reservation items: %w", err)
	}
	defer rows.Close()

	items := make([]cancelport.ReservationItem, 0)
	for rows.Next() {
		var item cancelport.ReservationItem
		if err := rows.Scan(&item.SKUID, &item.Quantity); err != nil {
			return nil, fmt.Errorf("scan order reservation item: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read order reservation items: %w", err)
	}
	return items, nil
}

func (r *OrderRepository) MarkCancelled(ctx context.Context, orderID int) error {
	db := database.Conn(ctx, r.pool)
	if _, err := db.Exec(
		ctx,
		`UPDATE sub_orders SET status = 'cancelled', updated_at = now()
WHERE order_id = $1 AND status = 'pending_payment'`,
		orderID,
	); err != nil {
		return fmt.Errorf("cancel sub-orders: %w", err)
	}
	tag, err := db.Exec(
		ctx,
		`UPDATE orders SET status = 'cancelled', updated_at = now()
WHERE id = $1 AND status = 'pending_payment'`,
		orderID,
	)
	if err != nil {
		return fmt.Errorf("cancel order: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return domain.ErrOrderCannotCancel
	}
	return nil
}

func (r *OrderRepository) Load(
	ctx context.Context,
	userID int,
	orderID int,
) (*domain.Order, error) {
	return loadOrder(ctx, database.Conn(ctx, r.pool), userID, orderID)
}

func (r *OrderRepository) ListDueOrderIDs(
	ctx context.Context,
	now time.Time,
	limit int,
) ([]int, error) {
	if limit <= 0 {
		return nil, nil
	}

	const query = `SELECT id
FROM orders
WHERE status = 'pending_payment'
  AND created_at <= $2::timestamptz - make_interval(secs => $3)
  AND (expiry_next_attempt_at IS NULL OR expiry_next_attempt_at <= $2)
ORDER BY COALESCE(expiry_next_attempt_at, created_at + make_interval(secs => $3)), id
LIMIT $1`
	rows, err := r.pool.Query(ctx, query, limit, now.UTC(), domain.PendingPaymentTTL.Seconds())
	if err != nil {
		return nil, fmt.Errorf("list due orders: %w", err)
	}
	defer rows.Close()

	ids := make([]int, 0, limit)
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan due order: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read due orders: %w", err)
	}
	return ids, nil
}

func (r *OrderRepository) ScheduleExpiryRetry(
	ctx context.Context,
	orderID int,
	failedAt time.Time,
) error {
	const query = `UPDATE orders
SET expiry_attempts = expiry_attempts + 1,
    expiry_next_attempt_at = $2::timestamptz + LEAST(
        INTERVAL '1 hour',
        INTERVAL '1 minute' * power(2, LEAST(expiry_attempts, 6))
    )
WHERE id = $1 AND status = 'pending_payment'
  AND (expiry_next_attempt_at IS NULL OR expiry_next_attempt_at <= $2)`
	if _, err := r.pool.Exec(ctx, query, orderID, failedAt.UTC()); err != nil {
		return fmt.Errorf("schedule order expiry retry: %w", err)
	}
	return nil
}
