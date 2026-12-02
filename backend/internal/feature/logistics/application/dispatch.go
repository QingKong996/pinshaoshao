package application

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"pinshaoshao/internal/feature/logistics/domain"
)

const (
	dispatchAttemptTimeout = 30 * time.Second
	dispatchMaxAttempts    = 10
)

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
			s.recordDispatchFailure(ctx, *dispatch, err)
		}
	}
}

func (service *ShipmentService) recordDispatchFailure(ctx context.Context, dispatch Dispatch, cause error) {
	if ctx.Err() != nil {
		return
	}
	attempts := dispatch.Attempts - dispatch.RetryBase
	stop := attempts >= dispatchMaxAttempts ||
		errors.Is(cause, domain.ErrProviderInvalid) || errors.Is(cause, domain.ErrOrderNotShippable)
	recorded, err := service.repository.RecordDispatchFailure(ctx, dispatch, cause.Error(), stop)
	if err != nil {
		slog.ErrorContext(ctx, "record shipment dispatch failure", "sub_order_id", dispatch.SubOrderID, "error", err)
		return
	}
	if !recorded {
		return
	}
	if stop || attempts == 5 {
		slog.ErrorContext(ctx, "shipment dispatch needs attention", "alert", "shipment_dispatch_failed",
			"sub_order_id", dispatch.SubOrderID, "attempts", attempts, "stopped", stop, "error", cause)
		return
	}
	slog.WarnContext(ctx, "retry shipment dispatch", "sub_order_id", dispatch.SubOrderID, "error", cause)
}
