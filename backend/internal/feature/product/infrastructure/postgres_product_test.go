//go:build integration

package infrastructure_test

import (
	"context"
	"pinshaoshao/internal/feature/product/application"
	productinfra "pinshaoshao/internal/feature/product/infrastructure"
	shopinfra "pinshaoshao/internal/feature/shop/infrastructure"
	"testing"

	"pinshaoshao/internal/feature/product/domain"

	shopdomain "pinshaoshao/internal/feature/shop/domain"
)

func TestProductRepository(t *testing.T) {
	ctx := context.Background()
	productRepository := productinfra.NewProductRepository(testPool)

	t.Run("creates a product", func(t *testing.T) {
		resetDatabase(t)
		shop := insertShop(t)

		product := &domain.Product{
			ShopID:      shop.ID,
			Name:        "T-shirt",
			Description: "Cotton T-shirt",
			Status:      domain.ProductStatusOffShelf,
		}
		if err := productRepository.CreateProduct(ctx, product); err != nil {
			t.Fatalf("create product: %v", err)
		}
		if product.ID == 0 {
			t.Fatal("product ID was not assigned")
		}

		got, err := productRepository.GetProductByID(ctx, product.ID)
		if err != nil {
			t.Fatalf("get product: %v", err)
		}
		if got.ShopID != shop.ID {
			t.Fatalf("shop ID = %d, want %d", got.ShopID, shop.ID)
		}
		if got.Name != product.Name || got.Description != product.Description {
			t.Fatalf("product = %+v, want %+v", got, product)
		}
		if got.Status != domain.ProductStatusOffShelf {
			t.Fatalf("status = %q, want %q", got.Status, domain.ProductStatusOffShelf)
		}
		if got.CreatedAt.IsZero() || got.UpdatedAt.IsZero() {
			t.Fatalf("timestamps are not set: %+v", got)
		}
	})

	t.Run("returns not found for an unknown product", func(t *testing.T) {
		resetDatabase(t)

		_, err := productRepository.GetProductByID(ctx, 404)
		requireErrorIs(t, err, domain.ErrProductNotFound)
	})

	t.Run("updates a product", func(t *testing.T) {
		resetDatabase(t)
		shop := insertShop(t)
		product := insertProduct(t, shop.ID)

		product.Name = "Hoodie"
		product.Description = "Warm hoodie"
		product.Status = domain.ProductStatusOnShelf
		if err := productRepository.UpdateProduct(ctx, product); err != nil {
			t.Fatalf("update product: %v", err)
		}

		got, err := productRepository.GetProductByID(ctx, product.ID)
		if err != nil {
			t.Fatalf("get product: %v", err)
		}
		if got.Name != "Hoodie" || got.Description != "Warm hoodie" {
			t.Fatalf("product = %+v, want updated fields", got)
		}
		if got.Status != domain.ProductStatusOnShelf {
			t.Fatalf("status = %q, want %q", got.Status, domain.ProductStatusOnShelf)
		}
	})

	t.Run("updates shelf status without replacing other fields", func(t *testing.T) {
		resetDatabase(t)
		shop := insertShop(t)
		product := insertProduct(t, shop.ID)
		product.Name = "Current name"
		product.Description = "Current description"
		if err := productRepository.UpdateProduct(ctx, product); err != nil {
			t.Fatalf("edit product: %v", err)
		}
		if err := productRepository.UpdateProductStatus(ctx, &domain.Product{
			ID: product.ID, ShopID: shop.ID, Status: domain.ProductStatusOnShelf,
		}); err != nil {
			t.Fatalf("put product on shelf: %v", err)
		}
		stored, err := productRepository.GetProductByID(ctx, product.ID)
		if err != nil || stored.Name != product.Name || stored.Description != product.Description || stored.Status != domain.ProductStatusOnShelf {
			t.Fatalf("stored product = %+v, err = %v", stored, err)
		}
	})

	t.Run("returns not found when updating an unknown product", func(t *testing.T) {
		resetDatabase(t)

		err := productRepository.UpdateProduct(ctx, &domain.Product{
			ID:     404,
			Name:   "ghost",
			Status: domain.ProductStatusOffShelf,
		})
		requireErrorIs(t, err, domain.ErrProductNotFound)
	})

	t.Run("does not expose a product summary from another shop", func(t *testing.T) {
		resetDatabase(t)
		shop := insertShop(t)
		otherShop := insertShopWithUsername(t, ctx, "shop02", "shop02@example.com")
		otherProduct := insertProduct(t, otherShop.ID)

		_, err := productRepository.GetProductSummaryByID(ctx, shop.ID, otherProduct.ID)
		requireErrorIs(t, err, domain.ErrProductNotFound)
	})

	t.Run("deletes a product and its skus", func(t *testing.T) {
		resetDatabase(t)
		shop := insertShop(t)
		product := insertProduct(t, shop.ID)
		skuRepository := productinfra.NewProductSKURepository(testPool)
		createTestSKU(t, ctx, skuRepository, product.ID, map[string]string{"color": "black"}, 1999)

		if err := deleteProduct(ctx, productRepository, shop.ID, product.ID); err != nil {
			t.Fatalf("delete product: %v", err)
		}

		_, err := productRepository.GetProductByID(ctx, product.ID)
		requireErrorIs(t, err, domain.ErrProductNotFound)

		skus, err := skuRepository.ListProductSKUsByProductID(ctx, product.ID)
		if err != nil {
			t.Fatalf("list product skus: %v", err)
		}
		if len(skus) != 0 {
			t.Fatalf("product sku count = %d, want 0", len(skus))
		}
	})

	t.Run("does not delete a product from another shop", func(t *testing.T) {
		resetDatabase(t)
		shop := insertShop(t)
		otherShop := insertShopWithUsername(t, ctx, "shop02", "shop02@example.com")
		otherProduct := insertProduct(t, otherShop.ID)

		err := deleteProduct(ctx, productRepository, shop.ID, otherProduct.ID)
		requireErrorIs(t, err, domain.ErrProductNotFound)

		if _, err := productRepository.GetProductByID(ctx, otherProduct.ID); err != nil {
			t.Fatalf("get other shop product after rejected delete: %v", err)
		}
	})

	t.Run("does not update a product from another shop", func(t *testing.T) {
		resetDatabase(t)
		shop := insertShop(t)
		otherShop := insertShopWithUsername(t, ctx, "shop02", "shop02@example.com")
		otherProduct := insertProduct(t, otherShop.ID)

		err := productRepository.UpdateProduct(ctx, &domain.Product{
			ID:         otherProduct.ID,
			ShopID:     shop.ID,
			Name:       "Stolen",
			Status:     domain.ProductStatusOnShelf,
			CategoryID: nil,
		})
		requireErrorIs(t, err, domain.ErrProductNotFound)

		persisted, err := productRepository.GetProductByID(ctx, otherProduct.ID)
		if err != nil {
			t.Fatalf("get other shop product after rejected update: %v", err)
		}
		if persisted.Name != otherProduct.Name || persisted.Status != otherProduct.Status {
			t.Fatalf("product = %+v, want unchanged values", persisted)
		}
	})
}

func TestProductSummaryList(t *testing.T) {
	ctx := context.Background()
	productRepository := productinfra.NewProductRepository(testPool)
	categoryRepository := productinfra.NewProductCategoryRepository(testPool)
	skuRepository := productinfra.NewProductSKURepository(testPool)

	setupProducts := func(t *testing.T) (*shopdomain.Shop, *domain.Product, *domain.Product, *domain.Product) {
		t.Helper()

		resetDatabase(t)
		shop := insertShop(t)

		categoryZ := &domain.ProductCategory{ShopID: shop.ID, Name: "z-category"}
		if err := categoryRepository.CreateProductCategory(ctx, categoryZ); err != nil {
			t.Fatalf("create category: %v", err)
		}
		categoryA := &domain.ProductCategory{ShopID: shop.ID, Name: "a-category"}
		if err := categoryRepository.CreateProductCategory(ctx, categoryA); err != nil {
			t.Fatalf("create category: %v", err)
		}

		createProduct := func(name, description string, status domain.ProductStatus, categoryID *int) *domain.Product {
			product := &domain.Product{
				ShopID:      shop.ID,
				Name:        name,
				Description: description,
				Status:      status,
				CategoryID:  categoryID,
			}
			if err := productRepository.CreateProduct(ctx, product); err != nil {
				t.Fatalf("create product %q: %v", name, err)
			}
			return product
		}
		createSKU := func(product *domain.Product, spec string, price int64) {
			sku := &domain.ProductSKU{
				ProductID:  product.ID,
				Specs:      map[string]string{"variant": spec},
				PriceCents: price,
				IsEnabled:  true,
			}
			if err := createProductSKU(ctx, skuRepository, sku); err != nil {
				t.Fatalf("create sku for %q: %v", product.Name, err)
			}
		}

		alpha := createProduct("Alpha", "cotton shirt", domain.ProductStatusOnShelf, &categoryZ.ID)
		bravo := createProduct("Bravo", "warm hoodie", domain.ProductStatusOffShelf, &categoryA.ID)
		charlie := createProduct("Charlie", "cotton pants", domain.ProductStatusOnShelf, nil)

		createSKU(alpha, "1", 1000)
		createSKU(bravo, "1", 500)
		createSKU(bravo, "2", 800)
		createSKU(charlie, "1", 2000)

		otherShop := &shopdomain.Shop{
			Username:     "shop02",
			PasswordHash: testShopPassword,
			Email:        "shop02@example.com",
		}
		shopRepository := shopinfra.NewShopRepository(testPool)
		if err := shopRepository.CreateShop(ctx, otherShop); err != nil {
			t.Fatalf("create other shop: %v", err)
		}
		if err := shopRepository.CreateSession(ctx, otherShop, testTokenHash(otherShop.Username)); err != nil {
			t.Fatalf("create other shop session: %v", err)
		}
		if err := productRepository.CreateProduct(ctx, &domain.Product{
			ShopID: otherShop.ID,
			Name:   "Zulu",
			Status: domain.ProductStatusOnShelf,
		}); err != nil {
			t.Fatalf("create other shop product: %v", err)
		}

		return shop, alpha, bravo, charlie
	}

	t.Run("filters and paginates summaries", func(t *testing.T) {
		shop, _, _, charlie := setupProducts(t)

		result, err := productRepository.ListProductSummaries(ctx, shop.ID, application.ProductListFilter{
			Sort:     application.ProductSortName,
			Order:    application.ProductSortOrderAsc,
			Page:     2,
			PageSize: 2,
		})
		if err != nil {
			t.Fatalf("list products: %v", err)
		}
		if result.Total != 3 || len(result.Products) != 1 {
			t.Fatalf("total = %d, products = %d, want total 3 and one product", result.Total, len(result.Products))
		}
		if result.Products[0].ID != charlie.ID {
			t.Fatalf("product = %q, want Charlie", result.Products[0].Name)
		}

		result, err = productRepository.ListProductSummaries(ctx, shop.ID, application.ProductListFilter{
			Search: "COTTON",
			Status: domain.ProductStatusOnShelf,
			Sort:   application.ProductSortCreatedAt,
			Order:  application.ProductSortOrderDesc,
			Page:   1, PageSize: 10,
		})
		if err != nil {
			t.Fatalf("filter products: %v", err)
		}
		if result.Total != 2 || len(result.Products) != 2 {
			t.Fatalf("filtered products = %+v, want two cotton on-shelf products", result.Products)
		}
		if result.Products[0].Name != "Charlie" || result.Products[1].Name != "Alpha" {
			t.Fatalf("filtered products = %+v, want Charlie then Alpha", result.Products)
		}
	})

	t.Run("supports category and uncategorized filters", func(t *testing.T) {
		shop, alpha, bravo, charlie := setupProducts(t)

		result, err := productRepository.ListProductSummaries(ctx, shop.ID, application.ProductListFilter{
			CategoryID: alpha.CategoryID,
			Sort:       application.ProductSortName,
			Order:      application.ProductSortOrderAsc,
			Page:       1,
			PageSize:   10,
		})
		if err != nil {
			t.Fatalf("filter by category: %v", err)
		}
		if result.Total != 1 || len(result.Products) != 1 || result.Products[0].ID != alpha.ID {
			t.Fatalf("category products = %+v, want Alpha", result.Products)
		}

		result, err = productRepository.ListProductSummaries(ctx, shop.ID, application.ProductListFilter{
			Uncategorized: true,
			Sort:          application.ProductSortName,
			Order:         application.ProductSortOrderAsc,
			Page:          1,
			PageSize:      10,
		})
		if err != nil {
			t.Fatalf("filter uncategorized: %v", err)
		}
		if result.Total != 1 || len(result.Products) != 1 || result.Products[0].ID != charlie.ID {
			t.Fatalf("uncategorized products = %+v, want Charlie", result.Products)
		}

		result, err = productRepository.ListProductSummaries(ctx, shop.ID, application.ProductListFilter{
			Status:   domain.ProductStatusOffShelf,
			Sort:     application.ProductSortName,
			Order:    application.ProductSortOrderAsc,
			Page:     1,
			PageSize: 10,
		})
		if err != nil {
			t.Fatalf("filter by status: %v", err)
		}
		if result.Total != 1 || len(result.Products) != 1 || result.Products[0].ID != bravo.ID {
			t.Fatalf("off-shelf products = %+v, want Bravo", result.Products)
		}
	})

	t.Run("sorts by product fields and aggregates", func(t *testing.T) {
		shop, _, _, _ := setupProducts(t)

		tests := []struct {
			name  string
			sort  application.ProductSort
			order application.ProductSortOrder
			want  []string
		}{
			{"name ascending", application.ProductSortName, application.ProductSortOrderAsc, []string{"Alpha", "Bravo", "Charlie"}},
			{"name descending", application.ProductSortName, application.ProductSortOrderDesc, []string{"Charlie", "Bravo", "Alpha"}},
			{"created newest first", application.ProductSortCreatedAt, application.ProductSortOrderDesc, []string{"Charlie", "Bravo", "Alpha"}},
			{"sku count descending", application.ProductSortSKUCount, application.ProductSortOrderDesc, []string{"Bravo", "Charlie", "Alpha"}},
			{"price ascending", application.ProductSortMinPrice, application.ProductSortOrderAsc, []string{"Bravo", "Alpha", "Charlie"}},
			{"category ascending", application.ProductSortCategory, application.ProductSortOrderAsc, []string{"Bravo", "Alpha", "Charlie"}},
		}

		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				result, err := productRepository.ListProductSummaries(ctx, shop.ID, application.ProductListFilter{
					Sort:     tt.sort,
					Order:    tt.order,
					Page:     1,
					PageSize: 10,
				})
				if err != nil {
					t.Fatalf("list products: %v", err)
				}
				if len(result.Products) != len(tt.want) {
					t.Fatalf("product count = %d, want %d", len(result.Products), len(tt.want))
				}
				for i, want := range tt.want {
					if result.Products[i].Name != want {
						t.Fatalf("product %d = %q, want %q", i, result.Products[i].Name, want)
					}
				}
			})
		}
	})
}
