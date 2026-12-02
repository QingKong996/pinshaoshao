package infrastructure

import (
	"context"
	"errors"
	"fmt"
	"pinshaoshao/internal/feature/logistics/application"
	"time"

	"pinshaoshao/internal/database"

	"github.com/jackc/pgx/v5"
)

func (r *ShipmentRepository) SaveDispatch(ctx context.Context, dispatch application.Dispatch) (application.Dispatch, error) {
	const query = `INSERT INTO shipment_dispatches (sub_order_id, shop_id, request, attempts, next_attempt_at)
VALUES ($1, $2, $3, 1, now() + INTERVAL '1 minute')
ON CONFLICT (sub_order_id) DO UPDATE SET
    attempts = shipment_dispatches.attempts + 1,
    retry_base = CASE WHEN shipment_dispatches.stopped_at IS NULL
        THEN shipment_dispatches.retry_base ELSE shipment_dispatches.attempts END,
    next_attempt_at = EXCLUDED.next_attempt_at,
    last_error = NULL,
    stopped_at = NULL
RETURNING request, attempts, retry_base`
	if err := r.pool.QueryRow(ctx, query, dispatch.SubOrderID, dispatch.ShopID, dispatch.Request).
		Scan(&dispatch.Request, &dispatch.Attempts, &dispatch.RetryBase); err != nil {
		return application.Dispatch{}, fmt.Errorf("save shipment dispatch: %w", err)
	}
	return dispatch, nil
}

func (r *ShipmentRepository) ClaimDueDispatch(ctx context.Context) (*application.Dispatch, error) {
	const query = `WITH due AS (
    SELECT sub_order_id
    FROM shipment_dispatches
    WHERE stopped_at IS NULL AND next_attempt_at <= now()
    ORDER BY next_attempt_at, sub_order_id
    LIMIT 1
    FOR UPDATE SKIP LOCKED
)
UPDATE shipment_dispatches d
SET next_attempt_at = now() + INTERVAL '1 minute', attempts = d.attempts + 1
FROM due
WHERE d.sub_order_id = due.sub_order_id
RETURNING d.sub_order_id, d.shop_id, d.request, d.attempts, d.retry_base`
	var dispatch application.Dispatch
	if err := r.pool.QueryRow(ctx, query).Scan(&dispatch.SubOrderID, &dispatch.ShopID, &dispatch.Request, &dispatch.Attempts, &dispatch.RetryBase); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("claim shipment dispatch: %w", err)
	}
	return &dispatch, nil
}

func (repository *ShipmentRepository) RecordDispatchFailure(ctx context.Context, dispatch application.Dispatch, cause string, stop bool) (bool, error) {
	const query = `UPDATE shipment_dispatches
SET last_error = $3, stopped_at = CASE WHEN $4 THEN now() ELSE NULL END,
    next_attempt_at = now() + make_interval(secs => $5)
WHERE sub_order_id = $1 AND attempts = $2 AND stopped_at IS NULL`
	failedAttempts := dispatch.Attempts - dispatch.RetryBase
	delay := min(time.Minute<<min(max(failedAttempts-1, 0), 5), 30*time.Minute)
	tag, err := repository.pool.Exec(ctx, query, dispatch.SubOrderID, dispatch.Attempts, cause, stop, int(delay.Seconds()))
	if err != nil {
		return false, fmt.Errorf("record shipment dispatch failure: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

func (r *ShipmentRepository) DeleteDispatch(ctx context.Context, subOrderID int) error {
	if _, err := database.Conn(ctx, r.pool).Exec(ctx, `DELETE FROM shipment_dispatches WHERE sub_order_id = $1`, subOrderID); err != nil {
		return fmt.Errorf("delete shipment dispatch: %w", err)
	}
	return nil
}
