package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"pinshaoshao/internal/database"
	"pinshaoshao/internal/feature/order/apperr"
	ordermodel "pinshaoshao/internal/feature/order/model"

	"github.com/jackc/pgx/v5"
)

func (r *OrderRepository) GetShippingTarget(
	ctx context.Context,
	shopID int,
	subOrderID int,
) (*ordermodel.ShipmentTarget, error) {
	return loadShippingTarget(ctx, database.Conn(ctx, r.pool), shopID, subOrderID, false)
}

func (r *OrderRepository) LoadShippingTarget(
	ctx context.Context,
	shopID int,
	subOrderID int,
	forUpdate bool,
) (*ordermodel.ShipmentTarget, error) {
	if !forUpdate {
		return r.GetShippingTarget(ctx, shopID, subOrderID)
	}
	tx, err := database.RequireTx(ctx)
	if err != nil {
		return nil, err
	}
	return loadShippingTarget(ctx, tx, shopID, subOrderID, true)
}

func loadShippingTarget(
	ctx context.Context,
	db database.DBTX,
	shopID int,
	subOrderID int,
	forUpdate bool,
) (*ordermodel.ShipmentTarget, error) {
	conditions := []string{"so.id = $1"}
	args := []any{subOrderID}
	if shopID > 0 {
		args = append(args, shopID)
		conditions = append(conditions, fmt.Sprintf("so.shop_id = $%d", len(args)))
	}

	query := `SELECT so.id, so.order_id, o.user_id, so.shop_id, so.shop_name,
       so.status::text, o.receiver_name, o.receiver_phone, o.shipping_address
FROM sub_orders so
JOIN orders o ON o.id = so.order_id
WHERE ` + strings.Join(conditions, " AND ")
	if forUpdate {
		query += `
FOR UPDATE OF so`
	}

	var target ordermodel.ShipmentTarget
	var status string
	if err := db.QueryRow(ctx, query, args...).Scan(
		&target.SubOrderID,
		&target.OrderID,
		&target.UserID,
		&target.ShopID,
		&target.ShopName,
		&status,
		&target.ReceiverName,
		&target.ReceiverPhone,
		&target.ShippingAddress,
	); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, apperr.ErrOrderNotFound
		}
		return nil, err
	}
	target.Status = ordermodel.SubOrderStatus(status)

	items, err := loadSubOrderItems(ctx, db, subOrderID)
	if err != nil {
		return nil, err
	}
	target.Items = items
	return &target, nil
}

func loadSubOrderItems(
	ctx context.Context,
	db database.DBTX,
	subOrderID int,
) ([]ordermodel.ShipmentItem, error) {
	const query = `SELECT sku_id, product_name, quantity
FROM order_item_snapshots
WHERE sub_order_id = $1
ORDER BY id`

	rows, err := db.Query(ctx, query, subOrderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]ordermodel.ShipmentItem, 0)
	for rows.Next() {
		var item ordermodel.ShipmentItem
		if err := rows.Scan(&item.SKUID, &item.ProductName, &item.Quantity); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

func (r *OrderRepository) LockOrder(ctx context.Context, orderID int) error {
	tx, err := database.RequireTx(ctx)
	if err != nil {
		return err
	}
	var id int
	if err := tx.QueryRow(ctx, `SELECT id FROM orders WHERE id = $1 FOR UPDATE`, orderID).Scan(&id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return apperr.ErrOrderNotFound
		}
		return err
	}
	return nil
}

func (r *OrderRepository) MarkSubOrderShipped(
	ctx context.Context,
	subOrderID int,
	shippedAt time.Time,
) error {
	tag, err := database.Conn(ctx, r.pool).Exec(ctx, `UPDATE sub_orders
SET status = 'shipped', updated_at = $2
WHERE id = $1 AND status = 'awaiting_shipment'`, subOrderID, shippedAt.UTC())
	if err != nil {
		return fmt.Errorf("mark sub-order shipped: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return apperr.ErrOrderStateInvalid
	}
	return nil
}

func (r *OrderRepository) MarkSubOrderCompleted(
	ctx context.Context,
	subOrderID int,
	deliveredAt time.Time,
) error {
	tag, err := database.Conn(ctx, r.pool).Exec(ctx, `UPDATE sub_orders
SET status = 'completed', updated_at = $2
WHERE id = $1 AND status = 'shipped'`, subOrderID, deliveredAt.UTC())
	if err != nil {
		return fmt.Errorf("mark sub-order completed: %w", err)
	}
	if tag.RowsAffected() != 1 {
		return apperr.ErrOrderStateInvalid
	}
	return nil
}

func (r *OrderRepository) LoadSubOrderStatusCounts(
	ctx context.Context,
	orderID int,
) (ordermodel.SubOrderStatusCounts, error) {
	const query = `SELECT COUNT(*),
       COUNT(*) FILTER (WHERE status = 'pending_payment'),
       COUNT(*) FILTER (WHERE status = 'awaiting_shipment'),
       COUNT(*) FILTER (WHERE status = 'shipped'),
       COUNT(*) FILTER (WHERE status = 'completed'),
       COUNT(*) FILTER (WHERE status = 'cancelled')
FROM sub_orders
WHERE order_id = $1`

	var counts ordermodel.SubOrderStatusCounts
	if err := database.Conn(ctx, r.pool).QueryRow(ctx, query, orderID).Scan(
		&counts.Total,
		&counts.Pending,
		&counts.Awaiting,
		&counts.Shipped,
		&counts.Completed,
		&counts.Cancelled,
	); err != nil {
		return ordermodel.SubOrderStatusCounts{}, err
	}
	return counts, nil
}

func (r *OrderRepository) SetOrderStatus(
	ctx context.Context,
	orderID int,
	status ordermodel.OrderStatus,
) error {
	if _, err := database.Conn(ctx, r.pool).Exec(
		ctx,
		`UPDATE orders SET status = $2::order_status, updated_at = now() WHERE id = $1`,
		orderID,
		status,
	); err != nil {
		return fmt.Errorf("update order status: %w", err)
	}
	return nil
}
