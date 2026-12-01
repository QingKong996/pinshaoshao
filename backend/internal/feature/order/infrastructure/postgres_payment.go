package infrastructure

import (
	"context"
	"errors"
	"fmt"
	"time"

	"pinshaoshao/internal/database"
	"pinshaoshao/internal/feature/order/domain"

	"github.com/jackc/pgx/v5"
)

func (r *OrderRepository) LockPaymentTarget(
	ctx context.Context,
	userID int,
	orderID int,
) (*domain.Order, error) {
	tx, err := database.RequireTx(ctx)
	if err != nil {
		return nil, err
	}
	const query = `SELECT id, user_id, status::text, total_amount_cents, created_at
FROM orders
WHERE id = $1 AND user_id = $2
FOR UPDATE`
	return scanPaymentTarget(tx.QueryRow(ctx, query, orderID, userID))
}

func (r *OrderRepository) LockSettlementTarget(
	ctx context.Context,
	orderID int,
) (*domain.Order, error) {
	tx, err := database.RequireTx(ctx)
	if err != nil {
		return nil, err
	}
	const query = `SELECT id, user_id, status::text, total_amount_cents, created_at
FROM orders
WHERE id = $1
FOR UPDATE`
	return scanPaymentTarget(tx.QueryRow(ctx, query, orderID))
}

func scanPaymentTarget(row pgx.Row) (*domain.Order, error) {
	var target domain.Order
	var status string
	if err := row.Scan(
		&target.ID,
		&target.UserID,
		&status,
		&target.TotalAmountCents,
		&target.CreatedAt,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrOrderNotFound
		}
		return nil, fmt.Errorf("load payment target: %w", err)
	}
	target.Status = domain.OrderStatus(status)
	return &target, nil
}

func (r *OrderRepository) MarkPaid(
	ctx context.Context,
	orderID int,
	paidAt time.Time,
) error {
	tag, err := database.Conn(ctx, r.pool).Exec(ctx, `
UPDATE orders
SET status = 'paid', paid_at = $2, updated_at = now()
WHERE id = $1 AND status = 'pending_payment'`, orderID, paidAt.UTC())
	if err != nil {
		return fmt.Errorf("mark order paid: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return domain.ErrOrderStateInvalid
	}
	return nil
}

func (r *OrderRepository) MarkSubOrdersAwaitingShipment(
	ctx context.Context,
	orderID int,
) error {
	if _, err := database.Conn(ctx, r.pool).Exec(ctx, `
UPDATE sub_orders
SET status = 'awaiting_shipment', updated_at = now()
WHERE order_id = $1 AND status = 'pending_payment'`, orderID); err != nil {
		return fmt.Errorf("mark sub-orders awaiting shipment: %w", err)
	}
	return nil
}
