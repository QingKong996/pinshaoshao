package application

import (
	"context"
	"log/slog"
	"time"
)

const dispatchAttemptTimeout = 30 * time.Second

func (s *ShipmentService) ProcessDueDispatches(ctx context.Context, limit int) {
	for processed := 0; processed < limit && ctx.Err() == nil; processed++ {
		dispatch, err := s.repository.ClaimDueDispatch(ctx)
		if err != nil {
			slog.ErrorContext(ctx, "claim shipment dispatch", "error", err)
			return
		}
		if dispatch == nil {
			return
		}
		attemptCtx, cancel := context.WithTimeout(ctx, dispatchAttemptTimeout)
		_, _, err = s.dispatch(attemptCtx, *dispatch)
		cancel()
		if err != nil {
			slog.WarnContext(ctx, "retry shipment dispatch", "sub_order_id", dispatch.SubOrderID, "error", err)
		}
	}
}
