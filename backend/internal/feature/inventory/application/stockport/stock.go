package stockport

import (
	"context"
	"errors"
)

type ReservationItem struct {
	SKUID    int
	Quantity int
}

var (
	ErrInventoryItemNotFound = errors.New("inventory item not found")
	ErrInventoryNotEmpty     = errors.New("inventory is not empty")
	ErrInsufficientStock     = errors.New("insufficient stock")
	ErrReservationInvalid    = errors.New("stock reservation is inconsistent")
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
