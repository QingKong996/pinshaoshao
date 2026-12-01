package application

import (
	"context"
	"fmt"
	"pinshaoshao/internal/feature/cart/domain"
	"pinshaoshao/internal/transaction"
)

type CartRepository interface {
	ListByUserID(ctx context.Context, userID int) ([]domain.CartItem, error)
	FindCatalogSKU(ctx context.Context, skuID int) (*domain.CatalogSKU, error)
	AddItem(
		ctx context.Context,
		userID int,
		item domain.CartItemSnapshot,
		quantity int,
	) (*domain.CartItem, error)
	UpdateQuantity(ctx context.Context, userID int, itemID int, quantity int) (*domain.CartItem, error)
	DeleteItem(ctx context.Context, userID int, itemID int) error
}

type CartService struct {
	cartRepository CartRepository
	transactor     transaction.Runner
}

func NewCartService(cartRepository CartRepository, transactor transaction.Runner) *CartService {
	return &CartService{
		cartRepository: cartRepository,
		transactor:     transactor,
	}
}

func (s *CartService) List(ctx context.Context, userID int) ([]domain.CartItem, error) {
	items, err := s.cartRepository.ListByUserID(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("service.ListCart: %w", err)
	}
	return items, nil
}

func (s *CartService) Add(ctx context.Context, userID int, skuID int, quantity int) (*domain.CartItem, error) {
	if skuID <= 0 {
		return nil, fmt.Errorf("service.AddCartItem: %w", domain.ErrInvalidSKUID)
	}
	if quantity <= 0 {
		return nil, fmt.Errorf("service.AddCartItem: %w", domain.ErrInvalidCartQuantity)
	}

	var item *domain.CartItem
	run := func(ctx context.Context) error {
		catalogSKU, err := s.cartRepository.FindCatalogSKU(ctx, skuID)
		if err != nil {
			return err
		}
		if catalogSKU == nil {
			return domain.ErrProductNotFound
		}
		if !catalogSKU.AvailableForCart() {
			return domain.ErrProductUnavailable
		}

		item, err = s.cartRepository.AddItem(ctx, userID, domain.CartItemSnapshot{
			ProductID:      catalogSKU.ProductID,
			SKUID:          catalogSKU.SKUID,
			ProductName:    catalogSKU.ProductName,
			Specs:          catalogSKU.Specs,
			UnitPriceCents: catalogSKU.PriceCents,
		}, quantity)
		return err
	}

	var err error
	if s.transactor != nil {
		err = s.transactor.WithinTx(ctx, run)
	} else {
		err = run(ctx)
	}
	if err != nil {
		return nil, fmt.Errorf("service.AddCartItem: %w", err)
	}
	return item, nil
}

func (s *CartService) UpdateQuantity(ctx context.Context, userID int, itemID int, quantity int) (*domain.CartItem, error) {
	if itemID <= 0 {
		return nil, fmt.Errorf("service.UpdateCartItem: %w", domain.ErrInvalidCartItemID)
	}
	if quantity <= 0 {
		return nil, fmt.Errorf("service.UpdateCartItem: %w", domain.ErrInvalidCartQuantity)
	}

	item, err := s.cartRepository.UpdateQuantity(ctx, userID, itemID, quantity)
	if err != nil {
		return nil, fmt.Errorf("service.UpdateCartItem: %w", err)
	}
	return item, nil
}

func (s *CartService) Delete(ctx context.Context, userID int, itemID int) error {
	if itemID <= 0 {
		return fmt.Errorf("service.DeleteCartItem: %w", domain.ErrInvalidCartItemID)
	}
	if err := s.cartRepository.DeleteItem(ctx, userID, itemID); err != nil {
		return fmt.Errorf("service.DeleteCartItem: %w", err)
	}
	return nil
}
