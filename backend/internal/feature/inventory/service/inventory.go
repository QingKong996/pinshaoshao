package service

import (
	"context"
	"fmt"
	"time"

	"pinshaoshao/internal/database"
	"pinshaoshao/internal/feature/inventory/apperr"
	"pinshaoshao/internal/feature/inventory/model"
)

type InventoryRepository interface {
	ListInventoryByShopID(ctx context.Context, shopID int) ([]model.InventoryItem, error)
	LockInventoryItem(ctx context.Context, shopID int, skuID int) (*model.InventoryItem, error)
	UpdateInventoryTotalStock(ctx context.Context, skuID int, totalStock int) (int64, time.Time, error)
	CreateEmptyForSKU(ctx context.Context, skuID int) error
	LockItemStock(ctx context.Context, productID int, skuID int) (*model.ReservationStock, error)
	ListItemStocksForProduct(ctx context.Context, productID int) ([]model.ReservationStock, error)
	DeleteForSKU(ctx context.Context, skuID int) error
	DeleteForProduct(ctx context.Context, productID int) error
	LockReservationStocks(ctx context.Context, skuIDs []int64) (map[int]model.ReservationStock, error)
	SetFrozenStocks(ctx context.Context, updates []model.ReservationStock) error
	SetCommittedStocks(ctx context.Context, updates []model.ReservationStock) error
}

type UpdateInventoryInput struct {
	TotalStock int
	Version    int64
}

type InventoryService struct {
	inventoryRepository InventoryRepository
	transactor          database.TxManager
}

func NewInventoryService(
	inventoryRepository InventoryRepository,
	transactor database.TxManager,
) *InventoryService {
	return &InventoryService{
		inventoryRepository: inventoryRepository,
		transactor:          transactor,
	}
}

func (s *InventoryService) List(ctx context.Context, shopID int) ([]model.InventoryItem, error) {
	items, err := s.inventoryRepository.ListInventoryByShopID(ctx, shopID)
	if err != nil {
		return nil, fmt.Errorf("service.ListInventory: %w", err)
	}
	return items, nil
}

func (s *InventoryService) Update(
	ctx context.Context,
	shopID int,
	skuID int,
	input UpdateInventoryInput,
) (*model.InventoryItem, error) {
	if input.TotalStock < 0 || input.Version < 0 {
		return nil, fmt.Errorf("service.UpdateInventory: %w", apperr.ErrInvalidInventoryUpdate)
	}

	var result *model.InventoryItem
	err := s.transactor.WithinTx(ctx, func(ctx context.Context) error {
		item, err := s.inventoryRepository.LockInventoryItem(ctx, shopID, skuID)
		if err != nil {
			return err
		}
		if item.Version != input.Version {
			return apperr.ErrInventoryVersion
		}
		if input.TotalStock < item.FrozenStock {
			return apperr.ErrInventoryBelowFrozen
		}
		version, updatedAt, err := s.inventoryRepository.UpdateInventoryTotalStock(ctx, skuID, input.TotalStock)
		if err != nil {
			return err
		}
		item.TotalStock = input.TotalStock
		item.Version = version
		item.UpdatedAt = updatedAt
		result = item
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("service.UpdateInventory: %w", err)
	}
	return result, nil
}

func (s *InventoryService) CreateEmptyForSKU(ctx context.Context, skuID int) error {
	if err := s.inventoryRepository.CreateEmptyForSKU(ctx, skuID); err != nil {
		return fmt.Errorf("service.CreateEmptyInventory: %w", err)
	}
	return nil
}

func (s *InventoryService) DeleteEmptyForSKU(ctx context.Context, productID int, skuID int) error {
	stock, err := s.inventoryRepository.LockItemStock(ctx, productID, skuID)
	if err != nil {
		return fmt.Errorf("service.DeleteEmptyInventory: %w", err)
	}
	if stock.TotalStock > 0 || stock.FrozenStock > 0 {
		return fmt.Errorf("service.DeleteEmptyInventory: %w", apperr.ErrInventoryNotEmpty)
	}
	if err := s.inventoryRepository.DeleteForSKU(ctx, skuID); err != nil {
		return fmt.Errorf("service.DeleteEmptyInventory: %w", err)
	}
	return nil
}

func (s *InventoryService) DeleteEmptyForProduct(ctx context.Context, productID int) error {
	stocks, err := s.inventoryRepository.ListItemStocksForProduct(ctx, productID)
	if err != nil {
		return fmt.Errorf("service.DeleteEmptyInventory: %w", err)
	}
	for _, stock := range stocks {
		if stock.TotalStock > 0 || stock.FrozenStock > 0 {
			return fmt.Errorf("service.DeleteEmptyInventory: %w", apperr.ErrInventoryNotEmpty)
		}
	}
	if err := s.inventoryRepository.DeleteForProduct(ctx, productID); err != nil {
		return fmt.Errorf("service.DeleteEmptyInventory: %w", err)
	}
	return nil
}

func (s *InventoryService) Freeze(ctx context.Context, items []model.ReservationItem) error {
	normalized, stocks, err := s.lockReservations(ctx, items)
	if err != nil {
		return fmt.Errorf("service.FreezeInventory: %w", err)
	}
	updates := make([]model.ReservationStock, 0, len(normalized))
	for _, item := range normalized {
		stock, exists := stocks[item.SKUID]
		if !exists {
			return fmt.Errorf("service.FreezeInventory: %w", apperr.ErrInventoryItemNotFound)
		}
		if !stock.CanFreeze(item.Quantity) {
			return fmt.Errorf("service.FreezeInventory: %w", apperr.ErrInsufficientStock)
		}
		updates = append(updates, model.ReservationStock{
			SKUID:       item.SKUID,
			TotalStock:  stock.TotalStock,
			FrozenStock: stock.FrozenStock + item.Quantity,
		})
	}
	if err := s.inventoryRepository.SetFrozenStocks(ctx, updates); err != nil {
		return fmt.Errorf("service.FreezeInventory: %w", err)
	}
	return nil
}

func (s *InventoryService) Release(ctx context.Context, items []model.ReservationItem) error {
	normalized, stocks, err := s.lockReservations(ctx, items)
	if err != nil {
		return fmt.Errorf("service.ReleaseInventory: %w", err)
	}
	updates := make([]model.ReservationStock, 0, len(normalized))
	for _, item := range normalized {
		stock, exists := stocks[item.SKUID]
		if !exists || !stock.CanRelease(item.Quantity) {
			return fmt.Errorf("service.ReleaseInventory: %w", apperr.ErrReservationInvalid)
		}
		updates = append(updates, model.ReservationStock{
			SKUID:       item.SKUID,
			TotalStock:  stock.TotalStock,
			FrozenStock: stock.FrozenStock - item.Quantity,
		})
	}
	if err := s.inventoryRepository.SetFrozenStocks(ctx, updates); err != nil {
		return fmt.Errorf("service.ReleaseInventory: %w", err)
	}
	return nil
}

func (s *InventoryService) Commit(ctx context.Context, items []model.ReservationItem) error {
	normalized, stocks, err := s.lockReservations(ctx, items)
	if err != nil {
		return fmt.Errorf("service.CommitInventory: %w", err)
	}
	updates := make([]model.ReservationStock, 0, len(normalized))
	for _, item := range normalized {
		stock, exists := stocks[item.SKUID]
		if !exists || !stock.CanCommit(item.Quantity) {
			return fmt.Errorf("service.CommitInventory: %w", apperr.ErrReservationInvalid)
		}
		updates = append(updates, model.ReservationStock{
			SKUID:       item.SKUID,
			TotalStock:  stock.TotalStock - item.Quantity,
			FrozenStock: stock.FrozenStock - item.Quantity,
		})
	}
	if err := s.inventoryRepository.SetCommittedStocks(ctx, updates); err != nil {
		return fmt.Errorf("service.CommitInventory: %w", err)
	}
	return nil
}

func (s *InventoryService) lockReservations(
	ctx context.Context,
	items []model.ReservationItem,
) ([]model.ReservationItem, map[int]model.ReservationStock, error) {
	normalized, err := model.NormalizeReservationItems(items)
	if err != nil {
		return nil, nil, err
	}
	skuIDs := make([]int64, 0, len(normalized))
	for _, item := range normalized {
		skuIDs = append(skuIDs, int64(item.SKUID))
	}
	stocks, err := s.inventoryRepository.LockReservationStocks(ctx, skuIDs)
	if err != nil {
		return nil, nil, err
	}
	return normalized, stocks, nil
}
