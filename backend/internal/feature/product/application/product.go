package application

import (
	"context"
	"errors"
	"fmt"
	"pinshaoshao/internal/feature/inventory/application/stockport"
	"pinshaoshao/internal/feature/product/domain"
	"pinshaoshao/internal/transaction"

	"strings"
)

const (
	defaultProductPageSize = 10
	maxProductPageSize     = 100
	maxProductPage         = 1_000_000
)

type CreateProductInput struct {
	Name        string
	Description string
	CategoryID  *int
	Status      domain.ProductStatus
}

type UpdateProductInput struct {
	Name        string
	Description string
	CategoryID  *int
	Status      domain.ProductStatus
}

// ProductRepository is the persistence the product service depends on.
type ProductRepository interface {
	CreateProduct(ctx context.Context, product *domain.Product) error
	GetProductSummaryByID(ctx context.Context, shopID int, productID int) (*ProductSummary, error)
	ListProductSummaries(ctx context.Context, shopID int, filter ProductListFilter) (*ProductListResult, error)
	UpdateProduct(ctx context.Context, product *domain.Product) error
	UpdateProductStatus(ctx context.Context, product *domain.Product) error
	LockProduct(ctx context.Context, shopID int, productID int) error
	DeleteProduct(ctx context.Context, shopID int, productID int) error
}

// ProductCategoryReader is the category lookup the product service depends on.
type ProductCategoryReader interface {
	GetProductCategoryByID(ctx context.Context, shopID int, categoryID int) (*domain.ProductCategory, error)
}

type ProductService struct {
	productRepository ProductRepository
	categoryReader    ProductCategoryReader
	inventory         stockport.Lifecycle
	transactor        transaction.Runner
}

func NewProductService(
	productRepository ProductRepository,
	categoryReader ProductCategoryReader,
	inventoryLifecycle stockport.Lifecycle,
	transactor transaction.Runner,
) *ProductService {
	return &ProductService{
		productRepository: productRepository,
		categoryReader:    categoryReader,
		inventory:         inventoryLifecycle,
		transactor:        transactor,
	}
}

// List returns a filtered and sorted page of products with their aggregates.
func (s *ProductService) List(ctx context.Context, shopID int, filter ProductListFilter) (*ProductListResult, error) {
	normalized, err := normalizeProductListFilter(filter)
	if err != nil {
		return nil, err
	}

	result, err := s.productRepository.ListProductSummaries(ctx, shopID, normalized)
	if err != nil {
		return nil, fmt.Errorf("service.ListProducts: %w", err)
	}
	return &ProductListResult{
		Products: result.Products,
		Page:     normalized.Page,
		PageSize: normalized.PageSize,
		Total:    result.Total,
	}, nil
}

// Get returns a product of the shop with its aggregates.
func (s *ProductService) Get(ctx context.Context, shopID int, productID int) (*ProductSummary, error) {
	product, err := s.productRepository.GetProductSummaryByID(ctx, shopID, productID)
	if err != nil {
		return nil, fmt.Errorf("service.GetProduct: %w", err)
	}
	return product, nil
}

// Create adds a product to the shop.
func (s *ProductService) Create(ctx context.Context, shopID int, input CreateProductInput) (*ProductSummary, error) {
	product, err := domain.NewProduct(shopID, input.Name, input.Description, input.CategoryID, input.Status)
	if err != nil {
		return nil, fmt.Errorf("service.CreateProduct: %w", err)
	}
	created, err := s.writeProduct(ctx, product, s.productRepository.CreateProduct)
	if err != nil {
		return nil, fmt.Errorf("service.CreateProduct: %w", err)
	}
	return created, nil
}

// Update replaces the editable fields of a product of the shop.
func (s *ProductService) Update(ctx context.Context, shopID int, productID int, input UpdateProductInput) (*ProductSummary, error) {
	product := &domain.Product{ID: productID, ShopID: shopID}
	if err := product.Revise(input.Name, input.Description, input.CategoryID, input.Status); err != nil {
		return nil, fmt.Errorf("service.UpdateProduct: %w", err)
	}
	updated, err := s.writeProduct(ctx, product, s.productRepository.UpdateProduct)
	if err != nil {
		return nil, fmt.Errorf("service.UpdateProduct: %w", err)
	}
	return updated, nil
}

func (service *ProductService) UpdateStatus(ctx context.Context, shopID int, productID int, status domain.ProductStatus) (*ProductSummary, error) {
	product := &domain.Product{ID: productID, ShopID: shopID}
	if err := product.ChangeStatus(status); err != nil {
		return nil, err
	}
	updated, err := service.writeProduct(ctx, product, service.productRepository.UpdateProductStatus)
	if err != nil {
		return nil, fmt.Errorf("service.UpdateProductStatus: %w", err)
	}
	return updated, nil
}

func (service *ProductService) writeProduct(ctx context.Context, product *domain.Product, write func(context.Context, *domain.Product) error) (*ProductSummary, error) {
	var summary *ProductSummary
	err := service.transactor.WithinTx(ctx, func(txCtx context.Context) error {
		if err := service.validateCategory(txCtx, product.ShopID, product.CategoryID); err != nil {
			return err
		}
		if err := write(txCtx, product); err != nil {
			return err
		}
		var err error
		summary, err = service.productRepository.GetProductSummaryByID(txCtx, product.ShopID, product.ID)
		return err
	})
	return summary, err
}

// Delete removes a product of the shop; its SKUs are removed with it.
func (s *ProductService) Delete(ctx context.Context, shopID int, productID int) error {
	err := s.transactor.WithinTx(ctx, func(ctx context.Context) error {
		if err := s.productRepository.LockProduct(ctx, shopID, productID); err != nil {
			return err
		}
		if err := s.inventory.DeleteEmptyForProduct(ctx, productID); err != nil {
			if errors.Is(err, stockport.ErrInventoryNotEmpty) {
				return domain.ErrProductHasInventory
			}
			return err
		}
		return s.productRepository.DeleteProduct(ctx, shopID, productID)
	})
	if err != nil {
		return fmt.Errorf("service.DeleteProduct: %w", err)
	}
	return nil
}

func (s *ProductService) validateCategory(ctx context.Context, shopID int, categoryID *int) error {
	if categoryID == nil {
		return nil
	}

	if _, err := s.categoryReader.GetProductCategoryByID(ctx, shopID, *categoryID); err != nil {
		if errors.Is(err, domain.ErrCategoryNotFound) {
			return domain.ErrInvalidCategoryID
		}
		return fmt.Errorf("get category: %w", err)
	}
	return nil
}

func normalizeProductListFilter(filter ProductListFilter) (ProductListFilter, error) {
	if filter.Page == 0 {
		filter.Page = 1
	}
	if filter.PageSize == 0 {
		filter.PageSize = defaultProductPageSize
	}
	if filter.Page < 1 || filter.Page > maxProductPage || filter.PageSize < 1 || filter.PageSize > maxProductPageSize {
		return ProductListFilter{}, domain.ErrInvalidProductListQuery
	}

	if filter.Sort == "" {
		filter.Sort = ProductSortCreatedAt
	}
	switch filter.Sort {
	case ProductSortCreatedAt,
		ProductSortUpdatedAt,
		ProductSortName,
		ProductSortCategory,
		ProductSortStatus,
		ProductSortSKUCount,
		ProductSortMinPrice:
	default:
		return ProductListFilter{}, domain.ErrInvalidProductListQuery
	}

	if filter.Order == "" {
		filter.Order = ProductSortOrderDesc
	}
	if filter.Order != ProductSortOrderAsc && filter.Order != ProductSortOrderDesc {
		return ProductListFilter{}, domain.ErrInvalidProductListQuery
	}

	if filter.Status != "" && filter.Status != domain.ProductStatusOnShelf && filter.Status != domain.ProductStatusOffShelf {
		return ProductListFilter{}, domain.ErrInvalidProductListQuery
	}
	if filter.CategoryID != nil && *filter.CategoryID <= 0 {
		return ProductListFilter{}, domain.ErrInvalidProductListQuery
	}
	if filter.CategoryID != nil && filter.Uncategorized {
		return ProductListFilter{}, domain.ErrInvalidProductListQuery
	}

	filter.Search = strings.TrimSpace(filter.Search)
	return filter, nil
}
