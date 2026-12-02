package application

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"pinshaoshao/internal/feature/product/domain"
)

// ProductCategoryRepository is the persistence the category service depends on.
type ProductCategoryRepository interface {
	ListProductCategoriesByShopID(ctx context.Context, shopID int) ([]domain.ProductCategory, error)
	GetProductCategoryByID(ctx context.Context, shopID int, categoryID int) (*domain.ProductCategory, error)
	CreateProductCategory(ctx context.Context, category *domain.ProductCategory) error
	UpdateProductCategory(ctx context.Context, category *domain.ProductCategory) error
	DeleteProductCategory(ctx context.Context, shopID int, categoryID int) error
}

type ProductCategoryService struct {
	categoryRepository ProductCategoryRepository
}

func NewProductCategoryService(categoryRepository ProductCategoryRepository) *ProductCategoryService {
	return &ProductCategoryService{categoryRepository: categoryRepository}
}

// List returns the categories of the shop ordered by name.
func (s *ProductCategoryService) List(ctx context.Context, shopID int) ([]domain.ProductCategory, error) {
	categories, err := s.categoryRepository.ListProductCategoriesByShopID(ctx, shopID)
	if err != nil {
		return nil, fmt.Errorf("service.ListProductCategories: %w", err)
	}
	return categories, nil
}

// Create adds a category to the shop.
func (s *ProductCategoryService) Create(ctx context.Context, shopID int, name string) (*domain.ProductCategory, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 50 {
		return nil, domain.ErrInvalidCategoryName
	}
	category := &domain.ProductCategory{
		ShopID: shopID,
		Name:   name,
	}

	if err := s.categoryRepository.CreateProductCategory(ctx, category); err != nil {
		return nil, fmt.Errorf("service.CreateProductCategory: %w", err)
	}
	return category, nil
}

// Update renames a category of the shop and returns it with its product count.
func (s *ProductCategoryService) Update(ctx context.Context, shopID int, categoryID int, name string) (*domain.ProductCategory, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 50 {
		return nil, domain.ErrInvalidCategoryName
	}
	category := &domain.ProductCategory{
		ID:     categoryID,
		ShopID: shopID,
		Name:   name,
	}

	if err := s.categoryRepository.UpdateProductCategory(ctx, category); err != nil {
		return nil, fmt.Errorf("service.UpdateProductCategory: %w", err)
	}

	updated, err := s.categoryRepository.GetProductCategoryByID(ctx, shopID, categoryID)
	if err != nil {
		return nil, fmt.Errorf("service.UpdateProductCategory: get category: %w", err)
	}
	return updated, nil
}

// Delete removes a category of the shop; its products become uncategorized.
func (s *ProductCategoryService) Delete(ctx context.Context, shopID int, categoryID int) error {
	if err := s.categoryRepository.DeleteProductCategory(ctx, shopID, categoryID); err != nil {
		return fmt.Errorf("service.DeleteProductCategory: %w", err)
	}
	return nil
}
