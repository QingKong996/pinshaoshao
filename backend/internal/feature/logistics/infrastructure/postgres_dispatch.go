package infrastructure

import (
	"context"
	"errors"
	"fmt"
	"pinshaoshao/internal/feature/logistics/application"

	"pinshaoshao/internal/database"

	"github.com/jackc/pgx/v5"
)

func (r *ShipmentRepository) SaveDispatch(ctx context.Context, dispatch application.Dispatch) (application.Dispatch, error) {
	const query = `INSERT INTO shipment_dispatches (sub_order_id, shop_id, request)
VALUES ($1, $2, $3)
ON CONFLICT (sub_order_id) DO UPDATE SET sub_order_id = EXCLUDED.sub_order_id
RETURNING request`
	if err := r.pool.QueryRow(ctx, query, dispatch.SubOrderID, dispatch.ShopID, dispatch.Request).
		Scan(&dispatch.Request); err != nil {
		return application.Dispatch{}, fmt.Errorf("save shipment dispatch: %w", err)
	}
	return dispatch, nil
}

func (r *ShipmentRepository) ClaimDueDispatch(ctx context.Context) (*application.Dispatch, error) {
	const query = `WITH due AS (
    SELECT sub_order_id
    FROM shipment_dispatches
    WHERE next_attempt_at <= now()
    ORDER BY next_attempt_at, sub_order_id
    LIMIT 1
    FOR UPDATE SKIP LOCKED
)
UPDATE shipment_dispatches d
SET next_attempt_at = now() + INTERVAL '1 minute'
FROM due
WHERE d.sub_order_id = due.sub_order_id
RETURNING d.sub_order_id, d.shop_id, d.request`
	var dispatch application.Dispatch
	if err := r.pool.QueryRow(ctx, query).Scan(&dispatch.SubOrderID, &dispatch.ShopID, &dispatch.Request); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("claim shipment dispatch: %w", err)
	}
	return &dispatch, nil
}

func (r *ShipmentRepository) DeleteDispatch(ctx context.Context, subOrderID int) error {
	if _, err := database.Conn(ctx, r.pool).Exec(ctx, `DELETE FROM shipment_dispatches WHERE sub_order_id = $1`, subOrderID); err != nil {
		return fmt.Errorf("delete shipment dispatch: %w", err)
	}
	return nil
}
