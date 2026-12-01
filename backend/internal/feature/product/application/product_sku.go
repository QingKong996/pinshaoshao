package application

import (
	"context"
	"errors"
	"fmt"
	"pinshaoshao/internal/feature/inventory/application/stockport"
	"pinshaoshao/internal/feature/product/domain"
	"pinshaoshao/internal/transaction"
)

type CreateProductSKUInput struct {
	Specs      map[string]string
	PriceCents int64
	IsEnabled  *bool
}

// ProductReader is the product lookup the SKU service depends on.
type ProductReader interface {
	GetProductByID(ctx context.Context, id int) (*domain.Product, error)
}

// ProductSKURepository is the persistence the SKU service depends on.
type ProductSKURepository interface {
	CreateProductSKU(ctx context.Context, sku *domain.ProductSKU) error
	ListProductSKUsByProductID(ctx context.Context, productID int) ([]domain.ProductSKU, error)
	UpdateProductSKU(
		ctx context.Context,
		productID int,
		skuID int,
		update *domain.ProductSKUUpdate,
	) (*domain.ProductSKU, error)
	LockProduct(ctx context.Context, productID int) error
	DeleteProductSKU(ctx context.Context, productID int, skuID int) error
}

type ProductSKUService struct {
	productRepository ProductReader
	skuRepository     ProductSKURepository
	inventory         stockport.Lifecycle
	transactor        transaction.Runner
}

func NewProductSKUService(
	productRepository ProductReader,
	skuRepository ProductSKURepository,
	inventoryLifecycle stockport.Lifecycle,
	transactor transaction.Runner,
) *ProductSKUService {
	return &ProductSKUService{
		productRepository: productRepository,
		skuRepository:     skuRepository,
		inventory:         inventoryLifecycle,
		transactor:        transactor,
	}
}

// Create adds a SKU to a product owned by the shop.
func (s *ProductSKUService) Create(ctx context.Context, shopID int, productID int, input CreateProductSKUInput) (*domain.ProductSKU, error) {
	if err := s.ensureOwnedProduct(ctx, shopID, productID); err != nil {
		return nil, fmt.Errorf("service.CreateProductSKU: %w", err)
	}

	sku, err := domain.NewProductSKU(productID, input.Specs, input.PriceCents, input.IsEnabled)
	if err != nil {
		return nil, fmt.Errorf("service.CreateProductSKU: %w", err)
	}

	err = s.transactor.WithinTx(ctx, func(ctx context.Context) error {
		if err := s.skuRepository.LockProduct(ctx, productID); err != nil {
			return err
		}
		existing, err := s.skuRepository.ListProductSKUsByProductID(ctx, productID)
		if err != nil {
			return err
		}
		if err := domain.ValidateSKUSpecKeys(existing, sku.Specs, 0); err != nil {
			return err
		}
		if err := s.skuRepository.CreateProductSKU(ctx, sku); err != nil {
			return err
		}
		return s.inventory.CreateEmptyForSKU(ctx, sku.ID)
	})
	if err != nil {
		return nil, fmt.Errorf("service.CreateProductSKU: %w", err)
	}
	return sku, nil
}

// List returns the SKUs of a product owned by the shop.
func (s *ProductSKUService) List(ctx context.Context, shopID int, productID int) ([]domain.ProductSKU, error) {
	if err := s.ensureOwnedProduct(ctx, shopID, productID); err != nil {
		return nil, fmt.Errorf("service.ListProductSKUs: %w", err)
	}

	skus, err := s.skuRepository.ListProductSKUsByProductID(ctx, productID)
	if err != nil {
		return nil, fmt.Errorf("service.ListProductSKUs: %w", err)
	}
	return skus, nil
}

// Update partially updates a SKU of a product owned by the shop.
func (s *ProductSKUService) Update(ctx context.Context, shopID int, productID int, skuID int, update *domain.ProductSKUUpdate) (*domain.ProductSKU, error) {
	if err := s.ensureOwnedProduct(ctx, shopID, productID); err != nil {
		return nil, fmt.Errorf("service.UpdateProductSKU: %w", err)
	}

	normalized, err := update.Normalize()
	if err != nil {
		return nil, fmt.Errorf("service.UpdateProductSKU: %w", err)
	}

	var sku *domain.ProductSKU
	err = s.transactor.WithinTx(ctx, func(ctx context.Context) error {
		if err := s.skuRepository.LockProduct(ctx, productID); err != nil {
			return err
		}
		existing, err := s.skuRepository.ListProductSKUsByProductID(ctx, productID)
		if err != nil {
			return err
		}
		found := false
		for _, item := range existing {
			if item.ID == skuID {
				found = true
				break
			}
		}
		if !found {
			return domain.ErrProductSKUNotFound
		}
		if normalized.Specs != nil {
			if err := domain.ValidateSKUSpecKeys(existing, normalized.Specs, skuID); err != nil {
				return err
			}
		}
		sku, err = s.skuRepository.UpdateProductSKU(
			ctx,
			productID,
			skuID,
			&normalized,
		)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("service.UpdateProductSKU: %w", err)
	}
	return sku, nil
}

// Delete removes a SKU of a product owned by the shop.
func (s *ProductSKUService) Delete(ctx context.Context, shopID int, productID int, skuID int) error {
	if err := s.ensureOwnedProduct(ctx, shopID, productID); err != nil {
		return fmt.Errorf("service.DeleteProductSKU: %w", err)
	}

	err := s.transactor.WithinTx(ctx, func(ctx context.Context) error {
		if err := s.skuRepository.LockProduct(ctx, productID); err != nil {
			return err
		}
		if err := s.inventory.DeleteEmptyForSKU(ctx, productID, skuID); err != nil {
			switch {
			case errors.Is(err, stockport.ErrInventoryNotEmpty):
				return domain.ErrProductSKUHasInventory
			case errors.Is(err, stockport.ErrInventoryItemNotFound):
				return domain.ErrProductSKUNotFound
			default:
				return err
			}
		}
		return s.skuRepository.DeleteProductSKU(ctx, productID, skuID)
	})
	if err != nil {
		return fmt.Errorf("service.DeleteProductSKU: %w", err)
	}
	return nil
}

// ensureOwnedProduct returns ErrProductNotFound for a missing or foreign product.
func (s *ProductSKUService) ensureOwnedProduct(ctx context.Context, shopID int, productID int) error {
	product, err := s.productRepository.GetProductByID(ctx, productID)
	if err != nil {
		if errors.Is(err, domain.ErrProductNotFound) {
			return domain.ErrProductNotFound
		}
		return fmt.Errorf("get product: %w", err)
	}
	if !product.BelongsTo(shopID) {
		return domain.ErrProductNotFound
	}
	return nil
}
