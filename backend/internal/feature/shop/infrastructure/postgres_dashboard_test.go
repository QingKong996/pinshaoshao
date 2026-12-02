//go:build integration

package infrastructure_test

import (
	"context"
	"math"
	inventoryinfra "pinshaoshao/internal/feature/inventory/infrastructure"
	productinfra "pinshaoshao/internal/feature/product/infrastructure"
	"pinshaoshao/internal/feature/shop/application"
	shopinfra "pinshaoshao/internal/feature/shop/infrastructure"
	"testing"

	"pinshaoshao/internal/database"
	productdomain "pinshaoshao/internal/feature/product/domain"
)

func TestDashboardRepositoryOverview(t *testing.T) {
	ctx := context.Background()
	dashboardRepository := shopinfra.NewDashboardRepository(testPool)
	productRepository := productinfra.NewProductRepository(testPool)
	categoryRepository := productinfra.NewProductCategoryRepository(testPool)
	skuRepository := productinfra.NewProductSKURepository(testPool)

	t.Run("aggregates the counters of the shop", func(t *testing.T) {
		resetDatabase(t)
		shop := insertShop(t)

		category := &productdomain.ProductCategory{ShopID: shop.ID, Name: "clothes"}
		if err := categoryRepository.CreateProductCategory(ctx, category); err != nil {
			t.Fatalf("create category: %v", err)
		}

		onShelf := &productdomain.Product{
			ShopID:     shop.ID,
			Name:       "T-shirt",
			Status:     productdomain.ProductStatusOnShelf,
			CategoryID: &category.ID,
		}
		if err := productRepository.CreateProduct(ctx, onShelf); err != nil {
			t.Fatalf("create on-shelf product: %v", err)
		}
		offShelf := &productdomain.Product{
			ShopID: shop.ID,
			Name:   "Hoodie",
			Status: productdomain.ProductStatusOffShelf,
		}
		if err := productRepository.CreateProduct(ctx, offShelf); err != nil {
			t.Fatalf("create off-shelf product: %v", err)
		}

		black := createTestSKU(t, ctx, skuRepository, onShelf.ID, map[string]string{"variant": "black"}, 1000)
		setTestInventory(t, ctx, black.ID, 3, 0)
		createTestSKU(t, ctx, skuRepository, onShelf.ID, map[string]string{"variant": "white"}, 2000)
		disabledSKU := &productdomain.ProductSKU{
			ProductID:  onShelf.ID,
			Specs:      map[string]string{"variant": "disabled"},
			PriceCents: 3000,
			IsEnabled:  false,
		}
		if err := database.NewTransactor(testPool).WithinTx(ctx, func(ctx context.Context) error {
			if err := skuRepository.CreateProductSKU(ctx, disabledSKU); err != nil {
				return err
			}
			return inventoryinfra.NewInventoryRepository(testPool).CreateEmptyForSKU(ctx, disabledSKU.ID)
		}); err != nil {
			t.Fatalf("create disabled SKU: %v", err)
		}
		offShelfSKU := createTestSKU(t, ctx, skuRepository, offShelf.ID, map[string]string{"size": "M"}, 500)
		setTestInventory(t, ctx, offShelfSKU.ID, 2, 0)

		otherShop := insertShopWithUsername(t, ctx, "shop02", "shop02@example.com")
		otherProduct := &productdomain.Product{
			ShopID: otherShop.ID,
			Name:   "Other shop product",
			Status: productdomain.ProductStatusOnShelf,
		}
		if err := productRepository.CreateProduct(ctx, otherProduct); err != nil {
			t.Fatalf("create other shop product: %v", err)
		}
		otherSKU := createTestSKU(t, ctx, skuRepository, otherProduct.ID, map[string]string{"variant": "other"}, 100)
		setTestInventory(t, ctx, otherSKU.ID, 100, 0)

		stats, err := dashboardRepository.GetDashboardStats(ctx, shop.ID)
		if err != nil {
			t.Fatalf("get dashboard stats: %v", err)
		}
		if stats.ProductCount != 2 || stats.OnShelfProductCount != 1 {
			t.Fatalf("product counters = %+v, want 2 total and 1 on shelf", stats)
		}
		if stats.SKUCount != 4 || stats.CategoryCount != 1 {
			t.Fatalf("catalog counters = %+v, want 4 SKUs and 1 category", stats)
		}
		if stats.TotalStock != 5 || stats.InventoryValueCents != "4000" {
			t.Fatalf("inventory counters = %+v, want stock 5 and value 4000", stats)
		}
		if stats.OutOfStockSKUCount != 1 {
			t.Fatalf("out-of-stock SKU count = %d, want 1", stats.OutOfStockSKUCount)
		}
	})

	t.Run("preserves inventory value beyond bigint", func(t *testing.T) {
		resetDatabase(t)
		shop := insertShop(t)
		product := &productdomain.Product{ShopID: shop.ID, Name: "Product", Status: productdomain.ProductStatusOnShelf}
		if err := productRepository.CreateProduct(ctx, product); err != nil {
			t.Fatalf("create product: %v", err)
		}
		sku := createTestSKU(t, ctx, skuRepository, product.ID, map[string]string{}, math.MaxInt64)
		setTestInventory(t, ctx, sku.ID, 2, 0)

		stats, err := dashboardRepository.GetDashboardStats(ctx, shop.ID)
		if err != nil || stats.InventoryValueCents != "18446744073709551614" {
			t.Fatalf("inventory value: stats = %+v, err = %v", stats, err)
		}
	})

	t.Run("returns zero counters for an empty shop", func(t *testing.T) {
		resetDatabase(t)
		shop := insertShop(t)

		stats, err := dashboardRepository.GetDashboardStats(ctx, shop.ID)
		if err != nil {
			t.Fatalf("get dashboard stats: %v", err)
		}
		if *stats != (application.DashboardStats{InventoryValueCents: "0"}) {
			t.Fatalf("dashboard stats = %+v, want zero counters", stats)
		}
	})
}
