package infrastructure

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"pinshaoshao/internal/database"
	"pinshaoshao/internal/feature/order/application"
	"pinshaoshao/internal/feature/order/domain"

	"github.com/jackc/pgx/v5"
)

func (r *OrderRepository) ListMerchant(ctx context.Context, shopID int, filter application.MerchantOrderListFilter) (*application.MerchantOrderListResult, error) {
	var result *application.MerchantOrderListResult
	err := pgx.BeginTxFunc(ctx, r.pool, pgx.TxOptions{
		IsoLevel:   pgx.RepeatableRead,
		AccessMode: pgx.ReadOnly,
	}, func(tx pgx.Tx) error {
		where, args := merchantOrderFilter(shopID, filter)

		var total int64
		countQuery := `SELECT COUNT(*) FROM sub_orders so ` + where
		if err := tx.QueryRow(ctx, countQuery, args...).Scan(&total); err != nil {
			return fmt.Errorf("count: %w", err)
		}

		limitIndex := len(args) + 1
		offsetIndex := len(args) + 2
		query := fmt.Sprintf(`SELECT so.id, so.order_id, so.status::text, so.total_amount_cents,
       COALESCE(SUM(ois.quantity), 0) AS item_count,
       o.paid_at, so.created_at
FROM sub_orders so
JOIN orders o ON o.id = so.order_id
LEFT JOIN order_item_snapshots ois ON ois.sub_order_id = so.id
%s
GROUP BY so.id, o.id
ORDER BY so.created_at DESC, so.id DESC
LIMIT $%d OFFSET $%d`, where, limitIndex, offsetIndex)
		listArgs := append(args, filter.PageSize, (filter.Page-1)*filter.PageSize)

		orders, err := database.QueryStructs[application.MerchantOrderSummary](ctx, tx, query, listArgs...)
		if err != nil {
			return err
		}
		result = &application.MerchantOrderListResult{
			Orders:   orders,
			Page:     filter.Page,
			PageSize: filter.PageSize,
			Total:    total,
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("repository.ListMerchantOrders: %w", err)
	}
	return result, nil
}

func (r *OrderRepository) GetMerchant(ctx context.Context, shopID int, subOrderID int) (*application.MerchantOrderDetail, error) {
	var order *application.MerchantOrderDetail
	err := pgx.BeginTxFunc(ctx, r.pool, pgx.TxOptions{
		IsoLevel:   pgx.RepeatableRead,
		AccessMode: pgx.ReadOnly,
	}, func(tx pgx.Tx) error {
		var err error
		order, err = loadMerchantOrder(ctx, tx, shopID, subOrderID)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("repository.GetMerchantOrder: %w", err)
	}
	return order, nil
}

func loadMerchantOrder(
	ctx context.Context,
	db database.DBTX,
	shopID int,
	subOrderID int,
) (*application.MerchantOrderDetail, error) {
	const orderQuery = `SELECT so.id, so.order_id, so.status::text, so.total_amount_cents,
       o.paid_at, so.created_at, so.updated_at
FROM sub_orders so
JOIN orders o ON o.id = so.order_id
WHERE so.id = $1 AND so.shop_id = $2`

	order, err := database.QueryPartialStruct[application.MerchantOrderDetail](ctx, db, orderQuery, subOrderID, shopID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrOrderNotFound
		}
		return nil, err
	}
	const itemQuery = `SELECT ` + orderItemColumns + `
FROM order_item_snapshots ois
WHERE ois.sub_order_id = $1
ORDER BY ois.id`

	order.Items, err = database.QueryStructs[domain.OrderItem](ctx, db, itemQuery, subOrderID)
	if err != nil {
		return nil, err
	}
	for _, item := range order.Items {
		order.ItemCount += int64(item.Quantity)
	}
	return order, nil
}

func (r *OrderRepository) GetMerchantReceiver(
	ctx context.Context,
	shopID int,
	subOrderID int,
) (*application.MerchantOrderReceiver, error) {
	const query = `SELECT so.status::text, o.receiver_name, o.receiver_phone, o.shipping_address
FROM sub_orders so
JOIN orders o ON o.id = so.order_id
WHERE so.id = $1 AND so.shop_id = $2`

	receiver, err := database.QueryStruct[application.MerchantOrderReceiver](ctx, r.pool, query, subOrderID, shopID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrOrderNotFound
		}
		return nil, fmt.Errorf("repository.GetMerchantReceiver: %w", err)
	}
	return receiver, nil
}

func merchantOrderFilter(shopID int, filter application.MerchantOrderListFilter) (string, []any) {
	conditions := []string{"so.shop_id = $1"}
	args := []any{shopID}

	if filter.Status != "" {
		args = append(args, filter.Status)
		conditions = append(conditions, fmt.Sprintf("so.status = $%d", len(args)))
	}
	return "WHERE " + strings.Join(conditions, " AND "), args
}
