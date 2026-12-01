package application_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"pinshaoshao/internal/feature/inventory/application/stockport"
	"pinshaoshao/internal/feature/product/domain"
	"pinshaoshao/internal/feature/product/mocks"

	"pinshaoshao/internal/feature/product/application"

	"go.uber.org/mock/gomock"
)

func newTestProductService(t *testing.T) (*application.ProductService, *mocks.MockProductRepository, *mocks.MockProductCategoryReader) {
	t.Helper()

	ctrl := gomock.NewController(t)
	productRepository := mocks.NewMockProductRepository(ctrl)
	categoryReader := mocks.NewMockProductCategoryReader(ctrl)
	return application.NewProductService(
		productRepository,
		categoryReader,
		testInventoryLifecycle{},
		testTransactor{},
	), productRepository, categoryReader
}

func testProductSummary() *application.ProductSummary {
	return &application.ProductSummary{
		Product: domain.Product{
			ID:          1,
			ShopID:      1,
			Name:        "T-shirt",
			Description: "Cotton T-shirt",
			Status:      domain.ProductStatusOnShelf,
		},
		SKUCount: 2,
	}
}

func TestListProducts(t *testing.T) {
	ctx := context.Background()

	t.Run("returns a page of products with defaults", func(t *testing.T) {
		productService, productRepository, _ := newTestProductService(t)
		products := []application.ProductSummary{*testProductSummary()}

		productRepository.EXPECT().
			ListProductSummaries(ctx, 1, application.ProductListFilter{
				Sort:     application.ProductSortCreatedAt,
				Order:    application.ProductSortOrderDesc,
				Page:     1,
				PageSize: 10,
			}).
			Return(&application.ProductListResult{Products: products, Total: 1}, nil)

		got, err := productService.List(ctx, 1, application.ProductListFilter{})
		if err != nil {
			t.Fatalf("list products: %v", err)
		}
		if len(got.Products) != 1 {
			t.Fatalf("product count = %d, want 1", len(got.Products))
		}
		if got.Page != 1 || got.PageSize != 10 || got.Total != 1 {
			t.Fatalf("page metadata = %+v, want page 1 size 10 total 1", got)
		}
	})

	t.Run("forwards filters and sorting", func(t *testing.T) {
		productService, productRepository, _ := newTestProductService(t)
		categoryID := 2
		input := application.ProductListFilter{
			Search:     "  shirt  ",
			Status:     domain.ProductStatusOnShelf,
			CategoryID: &categoryID,
			Sort:       application.ProductSortMinPrice,
			Order:      application.ProductSortOrderAsc,
			Page:       3,
			PageSize:   5,
		}
		want := input
		want.Search = "shirt"

		productRepository.EXPECT().
			ListProductSummaries(ctx, 1, want).
			DoAndReturn(func(_ context.Context, _ int, got application.ProductListFilter) (*application.ProductListResult, error) {
				if got.Search != "shirt" {
					t.Fatalf("search = %q, want trimmed search", got.Search)
				}
				return &application.ProductListResult{Products: []application.ProductSummary{}, Total: 0}, nil
			})

		if _, err := productService.List(ctx, 1, input); err != nil {
			t.Fatalf("list products: %v", err)
		}
	})

	t.Run("rejects an invalid sort", func(t *testing.T) {
		productService, _, _ := newTestProductService(t)

		_, err := productService.List(ctx, 1, application.ProductListFilter{Sort: "price"})
		requireErrorIs(t, err, domain.ErrInvalidProductListQuery)
	})

	t.Run("repository failure", func(t *testing.T) {
		productService, productRepository, _ := newTestProductService(t)
		dbErr := errors.New("database is down")

		productRepository.EXPECT().
			ListProductSummaries(ctx, 1, application.ProductListFilter{
				Sort:     application.ProductSortCreatedAt,
				Order:    application.ProductSortOrderDesc,
				Page:     1,
				PageSize: 10,
			}).
			Return(nil, dbErr)

		_, err := productService.List(ctx, 1, application.ProductListFilter{})
		requireErrorIs(t, err, dbErr)
	})
}

func TestGetProduct(t *testing.T) {
	ctx := context.Background()

	t.Run("returns the product of the shop", func(t *testing.T) {
		productService, productRepository, _ := newTestProductService(t)

		productRepository.EXPECT().GetProductSummaryByID(ctx, 1, 2).Return(testProductSummary(), nil)

		got, err := productService.Get(ctx, 1, 2)
		if err != nil {
			t.Fatalf("get product: %v", err)
		}
		if got.ID != 1 {
			t.Fatalf("product ID = %d, want 1", got.ID)
		}
	})

	t.Run("unknown product", func(t *testing.T) {
		productService, productRepository, _ := newTestProductService(t)

		productRepository.EXPECT().
			GetProductSummaryByID(ctx, 1, 99).
			Return(nil, fmt.Errorf("product repository: %w", domain.ErrProductNotFound))

		_, err := productService.Get(ctx, 1, 99)
		requireErrorIs(t, err, domain.ErrProductNotFound)
	})
}

func TestCreateProduct(t *testing.T) {
	ctx := context.Background()

	t.Run("defaults to off the shelf without a category", func(t *testing.T) {
		productService, productRepository, _ := newTestProductService(t)
		created := testProductSummary()

		productRepository.EXPECT().CreateProduct(ctx, gomock.Any()).DoAndReturn(func(_ context.Context, product *domain.Product) error {
			if product.Status != domain.ProductStatusOffShelf {
				t.Fatalf("status = %q, want %q", product.Status, domain.ProductStatusOffShelf)
			}
			if product.CategoryID != nil {
				t.Fatalf("category ID = %v, want nil", product.CategoryID)
			}
			product.ID = created.ID
			return nil
		})
		productRepository.EXPECT().GetProductSummaryByID(ctx, 1, created.ID).Return(created, nil)

		got, err := productService.Create(ctx, 1, application.CreateProductInput{
			Name:        "T-shirt",
			Description: "Cotton T-shirt",
		})
		if err != nil {
			t.Fatalf("create product: %v", err)
		}
		if got.ID != created.ID {
			t.Fatalf("product ID = %d, want %d", got.ID, created.ID)
		}
	})

	t.Run("creates an on-shelf product in a category", func(t *testing.T) {
		productService, productRepository, categoryReader := newTestProductService(t)
		categoryID := 2
		created := testProductSummary()

		categoryReader.EXPECT().GetProductCategoryByID(ctx, 1, categoryID).Return(&domain.ProductCategory{ID: categoryID, ShopID: 1}, nil)
		productRepository.EXPECT().CreateProduct(ctx, gomock.Any()).DoAndReturn(func(_ context.Context, product *domain.Product) error {
			if product.Status != domain.ProductStatusOnShelf {
				t.Fatalf("status = %q, want %q", product.Status, domain.ProductStatusOnShelf)
			}
			if product.CategoryID == nil || *product.CategoryID != categoryID {
				t.Fatalf("category ID = %v, want %d", product.CategoryID, categoryID)
			}
			product.ID = created.ID
			return nil
		})
		productRepository.EXPECT().GetProductSummaryByID(ctx, 1, created.ID).Return(created, nil)

		_, err := productService.Create(ctx, 1, application.CreateProductInput{
			Name:       "T-shirt",
			Status:     domain.ProductStatusOnShelf,
			CategoryID: &categoryID,
		})
		if err != nil {
			t.Fatalf("create product: %v", err)
		}
	})

	t.Run("rejects a category of another shop", func(t *testing.T) {
		productService, _, categoryReader := newTestProductService(t)
		categoryID := 2

		categoryReader.EXPECT().
			GetProductCategoryByID(ctx, 1, categoryID).
			Return(nil, fmt.Errorf("category repository: %w", domain.ErrCategoryNotFound))

		_, err := productService.Create(ctx, 1, application.CreateProductInput{Name: "T-shirt", CategoryID: &categoryID})
		requireErrorIs(t, err, domain.ErrInvalidCategoryID)
	})

	t.Run("rejects a description that is too long", func(t *testing.T) {
		productService, _, _ := newTestProductService(t)

		_, err := productService.Create(ctx, 1, application.CreateProductInput{
			Name:        "T-shirt",
			Description: strings.Repeat("a", 5001),
		})
		requireErrorIs(t, err, domain.ErrInvalidProductDescription)
	})

	t.Run("repository failure", func(t *testing.T) {
		productService, productRepository, _ := newTestProductService(t)
		dbErr := errors.New("database is down")

		productRepository.EXPECT().CreateProduct(ctx, gomock.Any()).Return(dbErr)

		_, err := productService.Create(ctx, 1, application.CreateProductInput{Name: "T-shirt"})
		requireErrorIs(t, err, dbErr)
	})
}

func TestUpdateProduct(t *testing.T) {
	ctx := context.Background()

	t.Run("updates the product", func(t *testing.T) {
		productService, productRepository, _ := newTestProductService(t)
		updated := testProductSummary()

		productRepository.EXPECT().UpdateProduct(ctx, gomock.Any()).DoAndReturn(func(_ context.Context, product *domain.Product) error {
			if product.ID != 2 || product.ShopID != 1 {
				t.Fatalf("product = %+v, want id 2 of shop 1", product)
			}
			if product.Status != domain.ProductStatusOnShelf {
				t.Fatalf("status = %q, want %q", product.Status, domain.ProductStatusOnShelf)
			}
			return nil
		})
		productRepository.EXPECT().GetProductSummaryByID(ctx, 1, 2).Return(updated, nil)

		got, err := productService.Update(ctx, 1, 2, application.UpdateProductInput{
			Name:   "Hoodie",
			Status: domain.ProductStatusOnShelf,
		})
		if err != nil {
			t.Fatalf("update product: %v", err)
		}
		if got.ID != updated.ID {
			t.Fatalf("product ID = %d, want %d", got.ID, updated.ID)
		}
	})

	t.Run("unknown product", func(t *testing.T) {
		productService, productRepository, _ := newTestProductService(t)

		productRepository.EXPECT().
			UpdateProduct(ctx, gomock.Any()).
			Return(fmt.Errorf("product repository: %w", domain.ErrProductNotFound))

		_, err := productService.Update(ctx, 1, 99, application.UpdateProductInput{Name: "Hoodie", Status: domain.ProductStatusOnShelf})
		requireErrorIs(t, err, domain.ErrProductNotFound)
	})

	t.Run("rejects a category of another shop", func(t *testing.T) {
		productService, _, categoryReader := newTestProductService(t)
		categoryID := 2

		categoryReader.EXPECT().
			GetProductCategoryByID(ctx, 1, categoryID).
			Return(nil, fmt.Errorf("category repository: %w", domain.ErrCategoryNotFound))

		_, err := productService.Update(ctx, 1, 2, application.UpdateProductInput{
			Name:       "Hoodie",
			Status:     domain.ProductStatusOnShelf,
			CategoryID: &categoryID,
		})
		requireErrorIs(t, err, domain.ErrInvalidCategoryID)
	})

	t.Run("rejects a description that is too long", func(t *testing.T) {
		productService, _, _ := newTestProductService(t)

		_, err := productService.Update(ctx, 1, 2, application.UpdateProductInput{
			Name:        "Hoodie",
			Description: strings.Repeat("a", 5001),
			Status:      domain.ProductStatusOnShelf,
		})
		requireErrorIs(t, err, domain.ErrInvalidProductDescription)
	})
}

func TestDeleteProduct(t *testing.T) {
	ctx := context.Background()

	t.Run("deletes the product", func(t *testing.T) {
		productService, productRepository, _ := newTestProductService(t)

		productRepository.EXPECT().LockProduct(ctx, 1, 2).Return(nil)
		productRepository.EXPECT().DeleteProduct(ctx, 1, 2).Return(nil)

		if err := productService.Delete(ctx, 1, 2); err != nil {
			t.Fatalf("delete product: %v", err)
		}
	})

	t.Run("unknown product", func(t *testing.T) {
		productService, productRepository, _ := newTestProductService(t)

		productRepository.EXPECT().
			LockProduct(ctx, 1, 99).
			Return(fmt.Errorf("product repository: %w", domain.ErrProductNotFound))

		err := productService.Delete(ctx, 1, 99)
		requireErrorIs(t, err, domain.ErrProductNotFound)
	})

	t.Run("rejects a product with inventory", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		productRepository := mocks.NewMockProductRepository(ctrl)
		productService := application.NewProductService(
			productRepository,
			mocks.NewMockProductCategoryReader(ctrl),
			testInventoryLifecycle{
				deleteProductErr: fmt.Errorf("inventory: %w", stockport.ErrInventoryNotEmpty),
			},
			testTransactor{},
		)

		productRepository.EXPECT().LockProduct(ctx, 1, 2).Return(nil)

		err := productService.Delete(ctx, 1, 2)
		requireErrorIs(t, err, domain.ErrProductHasInventory)
	})
}
