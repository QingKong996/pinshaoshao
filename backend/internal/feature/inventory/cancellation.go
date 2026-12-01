package inventory

import (
	"context"
	"errors"

	cancelport "pinshaoshao/internal/coordination/cancellation/port"
	"pinshaoshao/internal/feature/inventory/apperr"
	"pinshaoshao/internal/feature/inventory/stockport"
)

type cancellationReservation struct {
	reservation stockport.Reservation
}

func (r cancellationReservation) Release(
	ctx context.Context,
	items []cancelport.ReservationItem,
) error {
	reservationItems := make([]stockport.ReservationItem, 0, len(items))
	for _, item := range items {
		reservationItems = append(reservationItems, stockport.ReservationItem{
			SKUID:    item.SKUID,
			Quantity: item.Quantity,
		})
	}
	err := r.reservation.Release(ctx, reservationItems)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, apperr.ErrReservationInvalid),
		errors.Is(err, apperr.ErrInventoryItemNotFound):
		return cancelport.ErrOrderStateInvalid
	default:
		return err
	}
}
