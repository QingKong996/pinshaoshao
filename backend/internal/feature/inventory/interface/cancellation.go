package interfaces

import (
	"context"
	"errors"

	cancelport "pinshaoshao/internal/coordination/cancellation/port"
	"pinshaoshao/internal/feature/inventory/application/stockport"
)

type cancellationReservation struct {
	reservation stockport.Reservation
}

func NewCancellationReservation(reservation stockport.Reservation) cancelport.Reservation {
	return cancellationReservation{reservation: reservation}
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
	case errors.Is(err, stockport.ErrReservationInvalid),
		errors.Is(err, stockport.ErrInventoryItemNotFound):
		return cancelport.ErrOrderStateInvalid
	default:
		return err
	}
}
