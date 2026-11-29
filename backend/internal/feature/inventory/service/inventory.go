package service

import (
	"context"
	"fmt"

	"pinshaoshao/internal/database"
	"pinshaoshao/internal/feature/inventory/apperr"
	"pinshaoshao/internal/feature/inventory/model"
)

type InventoryRepository interface {
	ListInventoryByShopID(ctx context.Context, shopID int) ([]model.InventoryItem, error)
	LockInventoryItem(
		ctx context.Context,
		db database.DBTX,
		shopID int,
		skuID int,
	) (*model.InventoryItem, error)
	GetInventoryItem(
		ctx context.Context,
		db database.DBTX,
		shopID int,
		skuID int,
	) (*model.InventoryItem, error)
	UpdateInventoryTotalStock(
		ctx context.Context,
		db database.DBTX,
		skuID int,
		totalStock int,
	) error
	CreateEmptyForSKU(ctx context.Context, db database.DBTX, skuID int) error
	LockItemStock(
		ctx context.Context,
		db database.DBTX,
		productID int,
		skuID int,
	) (*model.ReservationStock, error)
	ListItemStocksForProduct(
		ctx context.Context,
		db database.DBTX,
		productID int,
	) ([]model.ReservationStock, error)
	DeleteForSKU(ctx context.Context, db database.DBTX, skuID int) error
	DeleteForProduct(ctx context.Context, db database.DBTX, productID int) error
	LockReservationStocks(
		ctx context.Context,
		db database.DBTX,
		skuIDs []int64,
	) (map[int]model.ReservationStock, error)
	SetFrozenStock(
		ctx context.Context,
		db database.DBTX,
		skuID int,
		frozenStock int,
	) error
	SetCommittedStock(
		ctx context.Context,
		db database.DBTX,
		skuID int,
		totalStock int,
		frozenStock int,
	) error
}

type Transactor interface {
	WithinTx(ctx context.Context, fn func(context.Context, database.DBTX) error) error
}

type UpdateInventoryInput struct {
	TotalStock int
	Version    int64
}

type InventoryService struct {
	inventoryRepository InventoryRepository
	transactor          Transactor
}

func NewInventoryService(
	inventoryRepository InventoryRepository,
	transactor Transactor,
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
	err := s.transactor.WithinTx(ctx, func(ctx context.Context, db database.DBTX) error {
		item, err := s.inventoryRepository.LockInventoryItem(ctx, db, shopID, skuID)
		if err != nil {
			return err
		}
		if item.Version != input.Version {
			return apperr.ErrInventoryVersion
		}
		if input.TotalStock < item.FrozenStock {
			return apperr.ErrInventoryBelowFrozen
		}
		if err := s.inventoryRepository.UpdateInventoryTotalStock(
			ctx,
			db,
			skuID,
			input.TotalStock,
		); err != nil {
			return err
		}
		result, err = s.inventoryRepository.GetInventoryItem(ctx, db, shopID, skuID)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("service.UpdateInventory: %w", err)
	}
	return result, nil
}

func (s *InventoryService) CreateEmptyForSKU(
	ctx context.Context,
	db database.DBTX,
	skuID int,
) error {
	if err := s.inventoryRepository.CreateEmptyForSKU(ctx, db, skuID); err != nil {
		return fmt.Errorf("service.CreateEmptyInventory: %w", err)
	}
	return nil
}

func (s *InventoryService) DeleteEmptyForSKU(
	ctx context.Context,
	db database.DBTX,
	productID int,
	skuID int,
) error {
	stock, err := s.inventoryRepository.LockItemStock(ctx, db, productID, skuID)
	if err != nil {
		return fmt.Errorf("service.DeleteEmptyInventory: %w", err)
	}
	if stock.TotalStock > 0 || stock.FrozenStock > 0 {
		return fmt.Errorf("service.DeleteEmptyInventory: %w", apperr.ErrInventoryNotEmpty)
	}
	if err := s.inventoryRepository.DeleteForSKU(ctx, db, skuID); err != nil {
		return fmt.Errorf("service.DeleteEmptyInventory: %w", err)
	}
	return nil
}

func (s *InventoryService) DeleteEmptyForProduct(
	ctx context.Context,
	db database.DBTX,
	productID int,
) error {
	stocks, err := s.inventoryRepository.ListItemStocksForProduct(ctx, db, productID)
	if err != nil {
		return fmt.Errorf("service.DeleteEmptyInventory: %w", err)
	}
	for _, stock := range stocks {
		if stock.TotalStock > 0 || stock.FrozenStock > 0 {
			return fmt.Errorf("service.DeleteEmptyInventory: %w", apperr.ErrInventoryNotEmpty)
		}
	}
	if err := s.inventoryRepository.DeleteForProduct(ctx, db, productID); err != nil {
		return fmt.Errorf("service.DeleteEmptyInventory: %w", err)
	}
	return nil
}

func (s *InventoryService) Freeze(
	ctx context.Context,
	db database.DBTX,
	items []model.ReservationItem,
) error {
	normalized, stocks, err := s.lockReservations(ctx, db, items)
	if err != nil {
		return fmt.Errorf("service.FreezeInventory: %w", err)
	}
	for _, item := range normalized {
		stock, exists := stocks[item.SKUID]
		if !exists {
			return fmt.Errorf("service.FreezeInventory: %w", apperr.ErrInventoryItemNotFound)
		}
		if !stock.CanFreeze(item.Quantity) {
			return fmt.Errorf("service.FreezeInventory: %w", apperr.ErrInsufficientStock)
		}
	}
	for _, item := range normalized {
		stock := stocks[item.SKUID]
		if err := s.inventoryRepository.SetFrozenStock(
			ctx,
			db,
			item.SKUID,
			stock.FrozenStock+item.Quantity,
		); err != nil {
			return fmt.Errorf("service.FreezeInventory: %w", err)
		}
	}
	return nil
}

func (s *InventoryService) Release(
	ctx context.Context,
	db database.DBTX,
	items []model.ReservationItem,
) error {
	normalized, stocks, err := s.lockReservations(ctx, db, items)
	if err != nil {
		return fmt.Errorf("service.ReleaseInventory: %w", err)
	}
	for _, item := range normalized {
		stock, exists := stocks[item.SKUID]
		if !exists || !stock.CanRelease(item.Quantity) {
			return fmt.Errorf("service.ReleaseInventory: %w", apperr.ErrReservationInvalid)
		}
	}
	for _, item := range normalized {
		stock := stocks[item.SKUID]
		if err := s.inventoryRepository.SetFrozenStock(
			ctx,
			db,
			item.SKUID,
			stock.FrozenStock-item.Quantity,
		); err != nil {
			return fmt.Errorf("service.ReleaseInventory: %w", err)
		}
	}
	return nil
}

func (s *InventoryService) Commit(
	ctx context.Context,
	db database.DBTX,
	items []model.ReservationItem,
) error {
	normalized, stocks, err := s.lockReservations(ctx, db, items)
	if err != nil {
		return fmt.Errorf("service.CommitInventory: %w", err)
	}
	for _, item := range normalized {
		stock, exists := stocks[item.SKUID]
		if !exists || !stock.CanCommit(item.Quantity) {
			return fmt.Errorf("service.CommitInventory: %w", apperr.ErrReservationInvalid)
		}
	}
	for _, item := range normalized {
		stock := stocks[item.SKUID]
		if err := s.inventoryRepository.SetCommittedStock(
			ctx,
			db,
			item.SKUID,
			stock.TotalStock-item.Quantity,
			stock.FrozenStock-item.Quantity,
		); err != nil {
			return fmt.Errorf("service.CommitInventory: %w", err)
		}
	}
	return nil
}

func (s *InventoryService) lockReservations(
	ctx context.Context,
	db database.DBTX,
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
	stocks, err := s.inventoryRepository.LockReservationStocks(ctx, db, skuIDs)
	if err != nil {
		return nil, nil, err
	}
	return normalized, stocks, nil
}
