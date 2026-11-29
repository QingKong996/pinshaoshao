package inventory

import (
	"context"
	"errors"

	cancelport "pinshaoshao/internal/coordination/cancellation/port"
	"pinshaoshao/internal/database"
	"pinshaoshao/internal/feature/inventory/apperr"
)

type cancellationReservation struct {
	reservation Reservation
}

func (r cancellationReservation) Release(
	ctx context.Context,
	db database.DBTX,
	items []cancelport.ReservationItem,
) error {
	reservationItems := make([]ReservationItem, 0, len(items))
	for _, item := range items {
		reservationItems = append(reservationItems, ReservationItem{
			SKUID:    item.SKUID,
			Quantity: item.Quantity,
		})
	}
	err := r.reservation.Release(ctx, db, reservationItems)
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
