package application_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"pinshaoshao/internal/feature/inventory/application/stockport"
	"pinshaoshao/internal/feature/product/domain"
	"pinshaoshao/internal/feature/product/mocks"

	"pinshaoshao/internal/feature/product/application"

	"go.uber.org/mock/gomock"
)

var testProduct = &domain.Product{ID: 1, ShopID: 1, Name: "T-shirt"}

func newTestProductSKUService(t *testing.T) (*application.ProductSKUService, *mocks.MockProductReader, *mocks.MockProductSKURepository) {
	t.Helper()

	ctrl := gomock.NewController(t)
	productReader := mocks.NewMockProductReader(ctrl)
	skuRepository := mocks.NewMockProductSKURepository(ctrl)
	return application.NewProductSKUService(
		productReader,
		skuRepository,
		testInventoryLifecycle{},
		testTransactor{},
	), productReader, skuRepository
}

func expectProductSKULock(
	ctx context.Context,
	repository *mocks.MockProductSKURepository,
	skus ...domain.ProductSKU,
) {
	repository.EXPECT().LockProduct(ctx, testProduct.ID).Return(nil)
	repository.EXPECT().ListProductSKUsByProductID(ctx, testProduct.ID).Return(skus, nil)
}

func TestCreateProductSKU(t *testing.T) {
	ctx := context.Background()

	t.Run("creates an enabled SKU by default", func(t *testing.T) {
		skuService, productReader, skuRepository := newTestProductSKUService(t)

		productReader.EXPECT().GetProductByID(ctx, 1).Return(testProduct, nil)
		expectProductSKULock(ctx, skuRepository)
		skuRepository.EXPECT().CreateProductSKU(ctx, gomock.Any()).DoAndReturn(func(_ context.Context, sku *domain.ProductSKU) error {
			sku.ID = 1
			return nil
		})

		sku, err := skuService.Create(ctx, testProduct.ShopID, 1, application.CreateProductSKUInput{
			Specs:      map[string]string{"color": "black", "size": "M"},
			PriceCents: 1999,
		})
		if err != nil {
			t.Fatalf("create sku: %v", err)
		}
		if sku.ID == 0 {
			t.Fatal("sku ID was not assigned")
		}
		if sku.ProductID != 1 {
			t.Fatalf("product ID = %d, want 1", sku.ProductID)
		}
		if !sku.IsEnabled {
			t.Fatal("sku is disabled, want enabled by default")
		}
		if got := sku.Specs; got["color"] != "black" || got["size"] != "M" {
			t.Fatalf("specs = %v", got)
		}
	})

	t.Run("accepts an explicit disabled flag", func(t *testing.T) {
		skuService, productReader, skuRepository := newTestProductSKUService(t)
		disabled := false

		productReader.EXPECT().GetProductByID(ctx, 1).Return(testProduct, nil)
		expectProductSKULock(ctx, skuRepository)
		skuRepository.EXPECT().CreateProductSKU(ctx, gomock.Any()).Return(nil)

		sku, err := skuService.Create(ctx, testProduct.ShopID, 1, application.CreateProductSKUInput{
			Specs:     map[string]string{"color": "black"},
			IsEnabled: &disabled,
		})
		if err != nil {
			t.Fatalf("create sku: %v", err)
		}
		if sku.IsEnabled {
			t.Fatal("sku is enabled, want disabled")
		}
	})

	t.Run("normalizes missing specs to an empty object", func(t *testing.T) {
		skuService, productReader, skuRepository := newTestProductSKUService(t)

		productReader.EXPECT().GetProductByID(ctx, 1).Return(testProduct, nil)
		expectProductSKULock(ctx, skuRepository)
		skuRepository.EXPECT().CreateProductSKU(ctx, gomock.Any()).Return(nil)

		sku, err := skuService.Create(ctx, testProduct.ShopID, 1, application.CreateProductSKUInput{})
		if err != nil {
			t.Fatalf("create sku: %v", err)
		}
		if sku.Specs == nil {
			t.Fatal("specs is nil, want empty object")
		}
		if len(sku.Specs) != 0 {
			t.Fatalf("specs = %v, want empty", sku.Specs)
		}
	})

	t.Run("trims the spec keys and values", func(t *testing.T) {
		skuService, productReader, skuRepository := newTestProductSKUService(t)

		productReader.EXPECT().GetProductByID(ctx, 1).Return(testProduct, nil)
		expectProductSKULock(ctx, skuRepository)
		skuRepository.EXPECT().CreateProductSKU(ctx, gomock.Any()).Return(nil)

		sku, err := skuService.Create(ctx, testProduct.ShopID, 1, application.CreateProductSKUInput{
			Specs: map[string]string{" color ": " black "},
		})
		if err != nil {
			t.Fatalf("create sku: %v", err)
		}
		if got := sku.Specs["color"]; got != "black" {
			t.Fatalf("spec value = %q, want %q", got, "black")
		}
		if _, ok := sku.Specs[" color "]; ok {
			t.Fatalf("spec key was not trimmed: %v", sku.Specs)
		}
	})

	t.Run("rejects invalid specs", func(t *testing.T) {
		tests := map[string]map[string]string{
			"empty key":   {"": "black"},
			"empty value": {"color": " "},
			"long key":    {strings.Repeat("k", 21): "black"},
			"long value":  {"color": strings.Repeat("v", 51)},
			"too many specs": {
				"a": "1", "b": "2", "c": "3", "d": "4", "e": "5", "f": "6",
			},
			"duplicate after trim": {"color": "black", " color ": "white"},
		}
		for name, specs := range tests {
			t.Run(name, func(t *testing.T) {
				skuService, productReader, _ := newTestProductSKUService(t)

				productReader.EXPECT().GetProductByID(ctx, 1).Return(testProduct, nil)

				_, err := skuService.Create(ctx, testProduct.ShopID, 1, application.CreateProductSKUInput{Specs: specs})
				requireErrorIs(t, err, domain.ErrInvalidProductSKUSpecs)
			})
		}
	})

	t.Run("unknown product", func(t *testing.T) {
		skuService, productReader, _ := newTestProductSKUService(t)

		productReader.EXPECT().
			GetProductByID(ctx, 99).
			Return(nil, fmt.Errorf("product repository: %w", domain.ErrProductNotFound))

		_, err := skuService.Create(ctx, testProduct.ShopID, 99, application.CreateProductSKUInput{
			Specs: map[string]string{"color": "black"},
		})
		requireErrorIs(t, err, domain.ErrProductNotFound)
	})

	t.Run("rejects a product owned by another shop", func(t *testing.T) {
		skuService, productReader, _ := newTestProductSKUService(t)
		otherShopProduct := &domain.Product{ID: 1, ShopID: testProduct.ShopID + 1, Name: "T-shirt"}

		productReader.EXPECT().GetProductByID(ctx, 1).Return(otherShopProduct, nil)

		_, err := skuService.Create(ctx, testProduct.ShopID, 1, application.CreateProductSKUInput{
			Specs: map[string]string{"color": "black"},
		})
		requireErrorIs(t, err, domain.ErrProductNotFound)
	})

	t.Run("duplicate specs", func(t *testing.T) {
		skuService, productReader, skuRepository := newTestProductSKUService(t)

		productReader.EXPECT().GetProductByID(ctx, 1).Return(testProduct, nil)
		expectProductSKULock(ctx, skuRepository)
		skuRepository.EXPECT().
			CreateProductSKU(ctx, gomock.Any()).
			Return(fmt.Errorf("sku repository: %w", domain.ErrProductSKUAlreadyExists))

		_, err := skuService.Create(ctx, testProduct.ShopID, 1, application.CreateProductSKUInput{
			Specs:      map[string]string{"color": "black", "size": "M"},
			PriceCents: 1999,
		})
		requireErrorIs(t, err, domain.ErrProductSKUAlreadyExists)
	})

	t.Run("rejects spec keys that differ from existing skus", func(t *testing.T) {
		skuService, productReader, skuRepository := newTestProductSKUService(t)

		productReader.EXPECT().GetProductByID(ctx, 1).Return(testProduct, nil)
		expectProductSKULock(ctx, skuRepository, domain.ProductSKU{
			ID:    2,
			Specs: map[string]string{"colour": "black"},
		})

		_, err := skuService.Create(ctx, testProduct.ShopID, 1, application.CreateProductSKUInput{
			Specs: map[string]string{"colour": "white", "size": "L"},
		})
		requireErrorIs(t, err, domain.ErrProductSKUSpecsMismatch)
	})
}

func TestListProductSKUs(t *testing.T) {
	ctx := context.Background()

	t.Run("returns the SKUs of the product", func(t *testing.T) {
		skuService, productReader, skuRepository := newTestProductSKUService(t)
		skus := []domain.ProductSKU{
			{
				ID:         1,
				ProductID:  1,
				Specs:      map[string]string{"color": "black", "size": "M"},
				PriceCents: 1999,
			},
			{
				ID:         2,
				ProductID:  1,
				Specs:      map[string]string{"color": "white", "size": "L"},
				PriceCents: 1999,
			},
		}

		productReader.EXPECT().GetProductByID(ctx, 1).Return(testProduct, nil)
		skuRepository.EXPECT().ListProductSKUsByProductID(ctx, 1).Return(skus, nil)

		got, err := skuService.List(ctx, testProduct.ShopID, 1)
		if err != nil {
			t.Fatalf("list skus: %v", err)
		}
		if len(got) != len(skus) {
			t.Fatalf("sku count = %d, want %d", len(got), len(skus))
		}
	})

	t.Run("unknown product", func(t *testing.T) {
		skuService, productReader, _ := newTestProductSKUService(t)

		productReader.EXPECT().
			GetProductByID(ctx, 99).
			Return(nil, fmt.Errorf("product repository: %w", domain.ErrProductNotFound))

		_, err := skuService.List(ctx, testProduct.ShopID, 99)
		requireErrorIs(t, err, domain.ErrProductNotFound)
	})

	t.Run("does not expose a product owned by another shop", func(t *testing.T) {
		skuService, productReader, _ := newTestProductSKUService(t)
		otherShopProduct := &domain.Product{ID: 1, ShopID: testProduct.ShopID + 1, Name: "T-shirt"}

		productReader.EXPECT().GetProductByID(ctx, 1).Return(otherShopProduct, nil)

		_, err := skuService.List(ctx, testProduct.ShopID, 1)
		requireErrorIs(t, err, domain.ErrProductNotFound)
	})
}

func TestUpdateProductSKU(t *testing.T) {
	ctx := context.Background()

	t.Run("updates only the provided fields", func(t *testing.T) {
		skuService, productReader, skuRepository := newTestProductSKUService(t)
		price := int64(2999)

		productReader.EXPECT().GetProductByID(ctx, 1).Return(testProduct, nil)
		expectProductSKULock(ctx, skuRepository, domain.ProductSKU{ID: 5})
		skuRepository.EXPECT().
			UpdateProductSKU(ctx, 1, 5, gomock.Any()).
			DoAndReturn(func(_ context.Context, productID, skuID int, update *domain.ProductSKUUpdate) (*domain.ProductSKU, error) {
				if productID != 1 || skuID != 5 {
					t.Fatalf("product/sku = %d/%d, want 1/5", productID, skuID)
				}
				if update.PriceCents == nil || *update.PriceCents != 2999 {
					t.Fatalf("price update = %v, want 2999", update.PriceCents)
				}
				if update.Specs != nil || update.IsEnabled != nil {
					t.Fatalf("update = %+v, want only the price", update)
				}
				return &domain.ProductSKU{ID: 5, ProductID: 1, Specs: map[string]string{"color": "black"}, PriceCents: 2999, IsEnabled: true}, nil
			})

		got, err := skuService.Update(ctx, testProduct.ShopID, 1, 5, &domain.ProductSKUUpdate{PriceCents: &price})
		if err != nil {
			t.Fatalf("update sku: %v", err)
		}
		if got.PriceCents != 2999 {
			t.Fatalf("price = %d, want 2999", got.PriceCents)
		}
		if got.Specs["color"] != "black" || !got.IsEnabled {
			t.Fatalf("sku = %+v, want unchanged fields", got)
		}
	})

	t.Run("normalizes the specs", func(t *testing.T) {
		skuService, productReader, skuRepository := newTestProductSKUService(t)

		productReader.EXPECT().GetProductByID(ctx, 1).Return(testProduct, nil)
		expectProductSKULock(ctx, skuRepository, domain.ProductSKU{ID: 5})
		skuRepository.EXPECT().
			UpdateProductSKU(ctx, 1, 5, gomock.Any()).
			DoAndReturn(func(_ context.Context, _, _ int, update *domain.ProductSKUUpdate) (*domain.ProductSKU, error) {
				if update.Specs == nil || update.Specs["color"] != "black" {
					t.Fatalf("specs = %v, want color=black", update.Specs)
				}
				if _, ok := update.Specs[" color "]; ok {
					t.Fatalf("spec key was not trimmed: %v", update.Specs)
				}
				return &domain.ProductSKU{ID: 5, ProductID: 1, Specs: update.Specs}, nil
			})

		if _, err := skuService.Update(ctx, testProduct.ShopID, 1, 5, &domain.ProductSKUUpdate{
			Specs: map[string]string{" color ": " black "},
		}); err != nil {
			t.Fatalf("update sku: %v", err)
		}
	})

	t.Run("updates all fields", func(t *testing.T) {
		skuService, productReader, skuRepository := newTestProductSKUService(t)
		price := int64(2999)
		enabled := false

		productReader.EXPECT().GetProductByID(ctx, 1).Return(testProduct, nil)
		expectProductSKULock(ctx, skuRepository, domain.ProductSKU{ID: 5})
		skuRepository.EXPECT().
			UpdateProductSKU(ctx, 1, 5, gomock.Any()).
			DoAndReturn(func(_ context.Context, _, _ int, update *domain.ProductSKUUpdate) (*domain.ProductSKU, error) {
				if update.PriceCents == nil || *update.PriceCents != 2999 {
					t.Fatalf("price update = %v, want 2999", update.PriceCents)
				}
				if update.IsEnabled == nil || *update.IsEnabled {
					t.Fatalf("enabled update = %v, want false", update.IsEnabled)
				}
				if update.Specs == nil || update.Specs["size"] != "L" {
					t.Fatalf("specs = %v, want size=L", update.Specs)
				}
				return &domain.ProductSKU{ID: 5, ProductID: 1, Specs: update.Specs, PriceCents: 2999, IsEnabled: false}, nil
			})

		got, err := skuService.Update(ctx, testProduct.ShopID, 1, 5, &domain.ProductSKUUpdate{
			Specs:      map[string]string{"size": "L"},
			PriceCents: &price,
			IsEnabled:  &enabled,
		})
		if err != nil {
			t.Fatalf("update sku: %v", err)
		}
		if got.PriceCents != 2999 || got.IsEnabled {
			t.Fatalf("sku = %+v, want updated fields", got)
		}
	})

	t.Run("rejects an empty update", func(t *testing.T) {
		skuService, productReader, _ := newTestProductSKUService(t)
		productReader.EXPECT().GetProductByID(ctx, 1).Return(testProduct, nil)

		_, err := skuService.Update(ctx, testProduct.ShopID, 1, 5, &domain.ProductSKUUpdate{})
		requireErrorIs(t, err, domain.ErrInvalidProductSKUUpdate)
	})

	t.Run("rejects invalid specs", func(t *testing.T) {
		skuService, productReader, _ := newTestProductSKUService(t)

		productReader.EXPECT().GetProductByID(ctx, 1).Return(testProduct, nil)

		_, err := skuService.Update(ctx, testProduct.ShopID, 1, 5, &domain.ProductSKUUpdate{
			Specs: map[string]string{"": "black"},
		})
		requireErrorIs(t, err, domain.ErrInvalidProductSKUSpecs)
	})

	t.Run("unknown sku", func(t *testing.T) {
		skuService, productReader, skuRepository := newTestProductSKUService(t)

		productReader.EXPECT().GetProductByID(ctx, 1).Return(testProduct, nil)
		expectProductSKULock(ctx, skuRepository, domain.ProductSKU{ID: 5})

		price := int64(1)
		_, err := skuService.Update(ctx, testProduct.ShopID, 1, 99, &domain.ProductSKUUpdate{PriceCents: &price})
		requireErrorIs(t, err, domain.ErrProductSKUNotFound)
	})

	t.Run("does not expose a product owned by another shop", func(t *testing.T) {
		skuService, productReader, _ := newTestProductSKUService(t)
		otherShopProduct := &domain.Product{ID: 1, ShopID: testProduct.ShopID + 1, Name: "T-shirt"}

		productReader.EXPECT().GetProductByID(ctx, 1).Return(otherShopProduct, nil)

		price := int64(1)
		_, err := skuService.Update(ctx, testProduct.ShopID, 1, 5, &domain.ProductSKUUpdate{PriceCents: &price})
		requireErrorIs(t, err, domain.ErrProductNotFound)
	})

	t.Run("rejects spec keys that differ from the other skus", func(t *testing.T) {
		skuService, productReader, skuRepository := newTestProductSKUService(t)

		productReader.EXPECT().GetProductByID(ctx, 1).Return(testProduct, nil)
		expectProductSKULock(
			ctx,
			skuRepository,
			domain.ProductSKU{ID: 5, Specs: map[string]string{"color": "black"}},
			domain.ProductSKU{ID: 6, Specs: map[string]string{"color": "white"}},
		)

		_, err := skuService.Update(ctx, testProduct.ShopID, 1, 5, &domain.ProductSKUUpdate{
			Specs: map[string]string{"size": "L"},
		})
		requireErrorIs(t, err, domain.ErrProductSKUSpecsMismatch)
	})

	t.Run("duplicate specs", func(t *testing.T) {
		skuService, productReader, skuRepository := newTestProductSKUService(t)

		productReader.EXPECT().GetProductByID(ctx, 1).Return(testProduct, nil)
		expectProductSKULock(ctx, skuRepository, domain.ProductSKU{ID: 5})
		skuRepository.EXPECT().
			UpdateProductSKU(ctx, 1, 5, gomock.Any()).
			Return(nil, fmt.Errorf("sku repository: %w", domain.ErrProductSKUAlreadyExists))

		price := int64(0)
		_, err := skuService.Update(ctx, testProduct.ShopID, 1, 5, &domain.ProductSKUUpdate{PriceCents: &price})
		requireErrorIs(t, err, domain.ErrProductSKUAlreadyExists)
	})
}

func TestDeleteProductSKU(t *testing.T) {
	ctx := context.Background()

	t.Run("deletes the SKU", func(t *testing.T) {
		skuService, productReader, skuRepository := newTestProductSKUService(t)

		productReader.EXPECT().GetProductByID(ctx, 1).Return(testProduct, nil)
		skuRepository.EXPECT().LockProduct(ctx, 1).Return(nil)
		skuRepository.EXPECT().DeleteProductSKU(ctx, 1, 5).Return(nil)

		if err := skuService.Delete(ctx, testProduct.ShopID, 1, 5); err != nil {
			t.Fatalf("delete sku: %v", err)
		}
	})

	t.Run("unknown product", func(t *testing.T) {
		skuService, productReader, _ := newTestProductSKUService(t)

		productReader.EXPECT().
			GetProductByID(ctx, 99).
			Return(nil, fmt.Errorf("product repository: %w", domain.ErrProductNotFound))

		err := skuService.Delete(ctx, testProduct.ShopID, 99, 5)
		requireErrorIs(t, err, domain.ErrProductNotFound)
	})

	t.Run("does not expose a product owned by another shop", func(t *testing.T) {
		skuService, productReader, _ := newTestProductSKUService(t)
		otherShopProduct := &domain.Product{ID: 1, ShopID: testProduct.ShopID + 1, Name: "T-shirt"}

		productReader.EXPECT().GetProductByID(ctx, 1).Return(otherShopProduct, nil)

		err := skuService.Delete(ctx, testProduct.ShopID, 1, 5)
		requireErrorIs(t, err, domain.ErrProductNotFound)
	})

	t.Run("unknown sku", func(t *testing.T) {
		skuService, productReader, skuRepository := newTestProductSKUService(t)

		productReader.EXPECT().GetProductByID(ctx, 1).Return(testProduct, nil)
		skuRepository.EXPECT().LockProduct(ctx, 1).Return(nil)
		skuRepository.EXPECT().
			DeleteProductSKU(ctx, 1, 99).
			Return(fmt.Errorf("sku repository: %w", domain.ErrProductSKUNotFound))

		err := skuService.Delete(ctx, testProduct.ShopID, 1, 99)
		requireErrorIs(t, err, domain.ErrProductSKUNotFound)
	})

	t.Run("rejects a SKU with inventory", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		productReader := mocks.NewMockProductReader(ctrl)
		skuRepository := mocks.NewMockProductSKURepository(ctrl)
		skuService := application.NewProductSKUService(
			productReader,
			skuRepository,
			testInventoryLifecycle{
				deleteSKUErr: fmt.Errorf("inventory: %w", stockport.ErrInventoryNotEmpty),
			},
			testTransactor{},
		)

		productReader.EXPECT().GetProductByID(ctx, 1).Return(testProduct, nil)
		skuRepository.EXPECT().LockProduct(ctx, 1).Return(nil)

		err := skuService.Delete(ctx, testProduct.ShopID, 1, 5)
		requireErrorIs(t, err, domain.ErrProductSKUHasInventory)
	})
}
