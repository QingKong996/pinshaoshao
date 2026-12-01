package interfaces

import (
	"context"
	"errors"

	cancelport "pinshaoshao/internal/coordination/cancellation/port"
	"pinshaoshao/internal/feature/order/domain"
)

type cancellationAdapter struct {
	service OrderCanceller
}

func AdaptCancellation(service OrderCanceller) OrderCanceller {
	return cancellationAdapter{service: service}
}

func (a cancellationAdapter) Cancel(ctx context.Context, userID int, orderID int) error {
	err := a.service.Cancel(ctx, userID, orderID)
	switch {
	case errors.Is(err, cancelport.ErrInvalidOrderID):
		return domain.ErrInvalidOrderID
	case errors.Is(err, cancelport.ErrOrderNotFound):
		return domain.ErrOrderNotFound
	case errors.Is(err, cancelport.ErrOrderCannotCancel):
		return domain.ErrOrderCannotCancel
	case errors.Is(err, cancelport.ErrOrderStateInvalid):
		return domain.ErrOrderStateInvalid
	case errors.Is(err, cancelport.ErrPaymentProviderUnavailable):
		return domain.ErrPaymentProviderUnavailable
	default:
		return err
	}
}
