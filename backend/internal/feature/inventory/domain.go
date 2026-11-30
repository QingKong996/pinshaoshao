package inventory

import (
	"context"

	"pinshaoshao/internal/feature/inventory/apperr"
	"pinshaoshao/internal/feature/inventory/model"
)

type ReservationItem = model.ReservationItem

var (
	ErrInventoryItemNotFound = apperr.ErrInventoryItemNotFound
	ErrInventoryNotEmpty     = apperr.ErrInventoryNotEmpty
	ErrInsufficientStock     = apperr.ErrInsufficientStock
	ErrReservationInvalid    = apperr.ErrReservationInvalid
)

// Lifecycle owns inventory rows that are created and removed with catalog records.
type Lifecycle interface {
	CreateEmptyForSKU(ctx context.Context, skuID int) error
	DeleteEmptyForSKU(ctx context.Context, productID int, skuID int) error
	DeleteEmptyForProduct(ctx context.Context, productID int) error
}

// Reservation owns stock freezing for order placement and cancellation.
type Reservation interface {
	Freeze(ctx context.Context, items []ReservationItem) error
	Release(ctx context.Context, items []ReservationItem) error
	Commit(ctx context.Context, items []ReservationItem) error
}
