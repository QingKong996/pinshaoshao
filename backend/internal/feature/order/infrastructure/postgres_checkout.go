package infrastructure

import (
	"context"
	"errors"
	"fmt"
	"pinshaoshao/internal/feature/order/application"

	"pinshaoshao/internal/database"
	"pinshaoshao/internal/feature/order/domain"

	"github.com/jackc/pgx/v5"
)

func (r *OrderRepository) ClaimCheckout(
	ctx context.Context,
	userID int,
	claim application.CheckoutClaim,
) (application.CheckoutClaimResult, error) {
	db := database.Conn(ctx, r.pool)
	const insertQuery = `INSERT INTO orders
    (user_id, checkout_key, request_hash, receiver_name, receiver_phone, shipping_address)
VALUES ($1, $2::uuid, $3, $4, $5, $6)
ON CONFLICT (user_id, checkout_key) DO NOTHING
RETURNING id`

	var orderID int
	err := db.QueryRow(
		ctx,
		insertQuery,
		userID,
		claim.CheckoutKey,
		claim.RequestHash,
		claim.ReceiverName,
		claim.ReceiverPhone,
		claim.ShippingAddress,
	).Scan(&orderID)
	if err == nil {
		return application.CheckoutClaimResult{
			OrderID:     orderID,
			RequestHash: claim.RequestHash,
			Created:     true,
		}, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return application.CheckoutClaimResult{}, fmt.Errorf("repository.ClaimCheckout: %w", err)
	}

	const existingQuery = `SELECT id, request_hash
FROM orders
WHERE user_id = $1 AND checkout_key = $2::uuid`
	var existingID int
	var existingHash string
	if err := db.QueryRow(
		ctx,
		existingQuery,
		userID,
		claim.CheckoutKey,
	).Scan(&existingID, &existingHash); err != nil {
		return application.CheckoutClaimResult{}, fmt.Errorf("repository.ClaimCheckout: %w", err)
	}
	return application.CheckoutClaimResult{
		OrderID:     existingID,
		RequestHash: existingHash,
	}, nil
}

func (r *OrderRepository) SaveCheckout(
	ctx context.Context,
	orderID int,
	order domain.Order,
) error {
	db := database.Conn(ctx, r.pool)
	for _, subOrder := range order.SubOrders {
		const insertSubOrder = `INSERT INTO sub_orders
    (order_id, shop_id, shop_name, status, total_amount_cents)
VALUES ($1, $2, $3, $4::sub_order_status, $5)
RETURNING id`
		var subOrderID int
		if err := db.QueryRow(
			ctx,
			insertSubOrder,
			orderID,
			subOrder.ShopID,
			subOrder.ShopName,
			subOrder.Status,
			subOrder.TotalAmountCents,
		).Scan(&subOrderID); err != nil {
			return fmt.Errorf("repository.SaveCheckout: insert sub-order: %w", err)
		}

		for _, item := range subOrder.Items {
			const insertItem = `INSERT INTO order_item_snapshots
    (sub_order_id, product_id, sku_id, product_name, sku_specs, unit_price_cents, quantity)
VALUES ($1, $2, $3, $4, $5, $6, $7)`
			if _, err := db.Exec(
				ctx,
				insertItem,
				subOrderID,
				item.ProductID,
				item.SKUID,
				item.ProductName,
				item.Specs,
				item.UnitPriceCents,
				item.Quantity,
			); err != nil {
				return fmt.Errorf("repository.SaveCheckout: insert item: %w", err)
			}
		}
	}

	const updateOrder = `UPDATE orders
SET status = $2::order_status,
    total_amount_cents = $3,
    paid_at = $4,
    updated_at = now()
WHERE id = $1`
	if _, err := db.Exec(
		ctx,
		updateOrder,
		orderID,
		order.Status,
		order.TotalAmountCents,
		order.PaidAt,
	); err != nil {
		return fmt.Errorf("repository.SaveCheckout: update order: %w", err)
	}
	return nil
}
