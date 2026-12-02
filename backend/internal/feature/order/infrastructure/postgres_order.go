package infrastructure

import (
	"context"
	"errors"
	"fmt"

	"pinshaoshao/internal/database"
	"pinshaoshao/internal/feature/order/application"
	"pinshaoshao/internal/feature/order/domain"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type OrderRepository struct {
	pool *pgxpool.Pool
}

func NewOrderRepository(pool *pgxpool.Pool) *OrderRepository {
	return &OrderRepository{pool: pool}
}

func (r *OrderRepository) List(
	ctx context.Context,
	userID int,
	filter application.OrderListFilter,
) (*application.OrderListResult, error) {
	var result *application.OrderListResult

	err := pgx.BeginTxFunc(ctx, r.pool, pgx.TxOptions{
		IsoLevel:   pgx.RepeatableRead,
		AccessMode: pgx.ReadOnly,
	}, func(tx pgx.Tx) error {
		const countQuery = `SELECT COUNT(*) FROM orders WHERE user_id = $1`

		var total int64
		if err := tx.QueryRow(ctx, countQuery, userID).Scan(&total); err != nil {
			return fmt.Errorf("count: %w", err)
		}

		const query = `SELECT o.id, o.status::text, o.total_amount_cents,
       COALESCE(SUM(ois.quantity), 0) AS item_count,
       COUNT(DISTINCT so.id)::int AS shop_count,
       o.created_at
FROM orders o
LEFT JOIN sub_orders so ON so.order_id = o.id
LEFT JOIN order_item_snapshots ois ON ois.sub_order_id = so.id
WHERE o.user_id = $1
GROUP BY o.id
ORDER BY o.created_at DESC, o.id DESC
LIMIT $2 OFFSET $3`

		orders, err := database.QueryStructs[application.OrderSummary](ctx, tx, query, userID, filter.PageSize, (filter.Page-1)*filter.PageSize)
		if err != nil {
			return err
		}
		result = &application.OrderListResult{
			Orders:   orders,
			Page:     filter.Page,
			PageSize: filter.PageSize,
			Total:    total,
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("repository.ListOrders: %w", err)
	}
	return result, nil
}

func (r *OrderRepository) Get(ctx context.Context, userID int, orderID int) (*domain.Order, error) {
	var order *domain.Order
	err := pgx.BeginTxFunc(ctx, r.pool, pgx.TxOptions{
		IsoLevel:   pgx.RepeatableRead,
		AccessMode: pgx.ReadOnly,
	}, func(tx pgx.Tx) error {
		var err error
		order, err = loadOrder(ctx, tx, userID, orderID)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("repository.GetOrder: %w", err)
	}
	return order, nil
}

func loadOrder(ctx context.Context, db database.DBTX, userID int, orderID int) (*domain.Order, error) {
	const orderQuery = `SELECT id, user_id, checkout_key::text, status::text, total_amount_cents,
       receiver_name, receiver_phone, shipping_address, paid_at, created_at, updated_at
FROM orders
WHERE id = $1 AND user_id = $2`

	order, err := database.QueryPartialStruct[domain.Order](ctx, db, orderQuery, orderID, userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrOrderNotFound
		}
		return nil, err
	}
	order.SubOrders = make([]domain.SubOrder, 0)

	const subOrderQuery = `SELECT id, shop_id, shop_name, status::text, total_amount_cents, created_at, updated_at
FROM sub_orders
WHERE order_id = $1
ORDER BY id`

	rows, err := db.Query(ctx, subOrderQuery, orderID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	subOrderIndex := make(map[int]int)
	for rows.Next() {
		var subOrder domain.SubOrder
		var subStatus string
		if err := rows.Scan(
			&subOrder.ID,
			&subOrder.ShopID,
			&subOrder.ShopName,
			&subStatus,
			&subOrder.TotalAmountCents,
			&subOrder.CreatedAt,
			&subOrder.UpdatedAt,
		); err != nil {
			return nil, err
		}
		subOrder.OrderID = orderID
		subOrder.Status = domain.SubOrderStatus(subStatus)
		subOrder.Items = make([]domain.OrderItem, 0)
		subOrderIndex[subOrder.ID] = len(order.SubOrders)
		order.SubOrders = append(order.SubOrders, subOrder)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()

	const itemQuery = `SELECT ` + orderItemColumns + `
FROM order_item_snapshots ois
JOIN sub_orders so ON so.id = ois.sub_order_id
WHERE so.order_id = $1
ORDER BY ois.sub_order_id, ois.id`

	items, err := database.QueryStructs[domain.OrderItem](ctx, db, itemQuery, orderID)
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		index, ok := subOrderIndex[item.SubOrderID]
		if !ok {
			continue
		}
		order.SubOrders[index].Items = append(order.SubOrders[index].Items, item)
	}
	return order, nil
}

const orderItemColumns = `ois.id, ois.sub_order_id, ois.product_id, ois.sku_id, ois.product_name,
       ois.sku_specs AS specs, ois.unit_price_cents, ois.quantity, ois.line_amount_cents`
