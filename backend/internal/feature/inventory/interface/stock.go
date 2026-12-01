package interfaces

import (
	"context"
	"errors"

	"pinshaoshao/internal/feature/inventory/application"
	"pinshaoshao/internal/feature/inventory/application/stockport"
	"pinshaoshao/internal/feature/inventory/domain"
)

type stockAdapter struct {
	service *application.InventoryService
}

func NewStockAdapter(service *application.InventoryService) stockAdapter {
	return stockAdapter{service: service}
}

func (a stockAdapter) CreateEmptyForSKU(ctx context.Context, skuID int) error {
	return mapStockError(a.service.CreateEmptyForSKU(ctx, skuID))
}

func (a stockAdapter) DeleteEmptyForSKU(ctx context.Context, productID, skuID int) error {
	return mapStockError(a.service.DeleteEmptyForSKU(ctx, productID, skuID))
}

func (a stockAdapter) DeleteEmptyForProduct(ctx context.Context, productID int) error {
	return mapStockError(a.service.DeleteEmptyForProduct(ctx, productID))
}

func (a stockAdapter) Freeze(ctx context.Context, items []stockport.ReservationItem) error {
	return mapStockError(a.service.Freeze(ctx, reservationItems(items)))
}

func (a stockAdapter) Release(ctx context.Context, items []stockport.ReservationItem) error {
	return mapStockError(a.service.Release(ctx, reservationItems(items)))
}

func (a stockAdapter) Commit(ctx context.Context, items []stockport.ReservationItem) error {
	return mapStockError(a.service.Commit(ctx, reservationItems(items)))
}

func reservationItems(items []stockport.ReservationItem) []domain.ReservationItem {
	result := make([]domain.ReservationItem, 0, len(items))
	for _, item := range items {
		result = append(result, domain.ReservationItem{SKUID: item.SKUID, Quantity: item.Quantity})
	}
	return result
}

func mapStockError(err error) error {
	switch {
	case errors.Is(err, domain.ErrInventoryItemNotFound):
		return stockport.ErrInventoryItemNotFound
	case errors.Is(err, domain.ErrInventoryNotEmpty):
		return stockport.ErrInventoryNotEmpty
	case errors.Is(err, domain.ErrInsufficientStock):
		return stockport.ErrInsufficientStock
	case errors.Is(err, domain.ErrReservationInvalid):
		return stockport.ErrReservationInvalid
	default:
		return err
	}
}
