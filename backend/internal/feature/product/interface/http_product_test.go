package interfaces_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	producthttp "pinshaoshao/internal/feature/product/interface"
	shophttp "pinshaoshao/internal/feature/shop/interface"
	"strings"
	"testing"

	"pinshaoshao/internal/feature/product/domain"

	"pinshaoshao/internal/feature/product/mocks"

	"pinshaoshao/internal/feature/product/application"
	shopdomain "pinshaoshao/internal/feature/shop/domain"

	"github.com/gin-gonic/gin"
	"go.uber.org/mock/gomock"
)

func newTestProductController(t *testing.T) (*producthttp.ProductController, *mocks.MockProductService) {
	t.Helper()

	productService := mocks.NewMockProductService(gomock.NewController(t))
	return producthttp.NewProductController(productService), productService
}

func newProductRouter(t *testing.T, productController *producthttp.ProductController, shop *shopdomain.Shop) *gin.Engine {
	t.Helper()

	gin.SetMode(gin.TestMode)

	r := gin.New()
	protected := r.Group("")
	protected.Use(shophttp.AuthMiddleware(stubShopAuthenticator{shop: shop}))
	protected.GET("/products", productController.List)
	protected.POST("/products", productController.Create)
	protected.GET("/products/:productID", productController.Get)
	protected.PATCH("/products/:productID", productController.Update)
	protected.DELETE("/products/:productID", productController.Delete)
	return r
}

func newTestProductSummary() *application.ProductSummary {
	categoryID := 2
	categoryName := "clothes"
	minPrice := int64(1999)
	maxPrice := int64(2999)
	return &application.ProductSummary{
		Product: domain.Product{
			ID:          1,
			ShopID:      7,
			Name:        "T-shirt",
			Description: "Cotton T-shirt",
			Status:      domain.ProductStatusOnShelf,
			CategoryID:  &categoryID,
		},
		CategoryName:  &categoryName,
		SKUCount:      3,
		MinPriceCents: &minPrice,
		MaxPriceCents: &maxPrice,
	}
}

func TestProductList(t *testing.T) {
	activeShop := &shopdomain.Shop{ID: 7, Username: testShopUsername, Status: shopdomain.ShopStatusActive}

	t.Run("returns a paginated response", func(t *testing.T) {
		productController, productService := newTestProductController(t)
		productService.EXPECT().
			List(gomock.Any(), activeShop.ID, gomock.Any()).
			Return(&application.ProductListResult{
				Products: []application.ProductSummary{*newTestProductSummary()},
				Page:     1,
				PageSize: 10,
				Total:    11,
			}, nil)

		rec := doRequest(newProductRouter(t, productController, activeShop), http.MethodGet, "/products", "Bearer session-token", "")

		requireStatus(t, rec, http.StatusOK)

		var body producthttp.ProductListResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode product list: %v", err)
		}
		if len(body.Items) != 1 {
			t.Fatalf("product count = %d, want 1", len(body.Items))
		}
		if body.Items[0].Status != string(domain.ProductStatusOnShelf) || body.Items[0].SKUCount != 3 {
			t.Fatalf("product = %+v, want aggregates", body.Items[0])
		}
		if body.Items[0].CategoryID == nil || *body.Items[0].CategoryID != 2 {
			t.Fatalf("category ID = %v, want 2", body.Items[0].CategoryID)
		}
		if body.Items[0].CategoryName == nil || *body.Items[0].CategoryName != "clothes" {
			t.Fatalf("category name = %v, want clothes", body.Items[0].CategoryName)
		}
		if body.Items[0].MinPriceCents == nil || *body.Items[0].MinPriceCents != 1999 {
			t.Fatalf("min price = %v, want 1999", body.Items[0].MinPriceCents)
		}
		if body.Page != 1 || body.PageSize != 10 || body.Total != 11 || body.TotalPages != 2 {
			t.Fatalf("page metadata = %+v, want page 1 size 10 total 11 pages 2", body)
		}
	})

	t.Run("forwards list query parameters", func(t *testing.T) {
		productController, productService := newTestProductController(t)
		productService.EXPECT().
			List(gomock.Any(), activeShop.ID, gomock.Any()).
			DoAndReturn(func(_ context.Context, _ int, filter application.ProductListFilter) (*application.ProductListResult, error) {
				if filter.Page != 2 || filter.PageSize != 5 {
					t.Fatalf("pagination = %d/%d, want 2/5", filter.Page, filter.PageSize)
				}
				if filter.Sort != application.ProductSortMinPrice || filter.Order != application.ProductSortOrderAsc {
					t.Fatalf("sort = %s %s, want min_price asc", filter.Sort, filter.Order)
				}
				if filter.Search != "shirt" || filter.Status != domain.ProductStatusOnShelf {
					t.Fatalf("filters = %+v, want shirt on shelf", filter)
				}
				if filter.CategoryID == nil || *filter.CategoryID != 2 {
					t.Fatalf("category ID = %v, want 2", filter.CategoryID)
				}
				return &application.ProductListResult{
					Page:     filter.Page,
					PageSize: filter.PageSize,
					Total:    6,
				}, nil
			})

		rec := doRequest(
			newProductRouter(t, productController, activeShop),
			http.MethodGet,
			"/products?page=2&page_size=5&sort=min_price&order=asc&search=shirt&status=on_shelf&category_id=2",
			"Bearer session-token",
			"",
		)

		requireStatus(t, rec, http.StatusOK)

		var body producthttp.ProductListResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode product list: %v", err)
		}
		if body.Page != 2 || body.PageSize != 5 || body.TotalPages != 2 {
			t.Fatalf("page metadata = %+v, want page 2 size 5 pages 2", body)
		}
	})

	t.Run("returns an empty page", func(t *testing.T) {
		productController, productService := newTestProductController(t)
		productService.EXPECT().
			List(gomock.Any(), activeShop.ID, gomock.Any()).
			Return(&application.ProductListResult{
				Products: []application.ProductSummary{},
				Page:     1,
				PageSize: 10,
				Total:    0,
			}, nil)

		rec := doRequest(newProductRouter(t, productController, activeShop), http.MethodGet, "/products", "Bearer session-token", "")

		requireStatus(t, rec, http.StatusOK)

		var body producthttp.ProductListResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode product list: %v", err)
		}
		if body.Items == nil || len(body.Items) != 0 {
			t.Fatalf("items = %v, want an empty array", body.Items)
		}
		if body.TotalPages != 0 {
			t.Fatalf("total pages = %d, want 0", body.TotalPages)
		}
	})

	t.Run("rejects invalid query parameters", func(t *testing.T) {
		for _, path := range []string{
			"/products?page=0",
			"/products?page_size=101",
			"/products?sort=price",
			"/products?order=up",
			"/products?status=sold_out",
			"/products?category_id=0",
		} {
			t.Run(path, func(t *testing.T) {
				productController, _ := newTestProductController(t)

				rec := doRequest(newProductRouter(t, productController, activeShop), http.MethodGet, path, "Bearer session-token", "")

				requireStatus(t, rec, http.StatusBadRequest)
				requireError(t, rec, domain.ErrInvalidProductListQuery)
			})
		}
	})

	t.Run("rejects a category and uncategorized together", func(t *testing.T) {
		productController, productService := newTestProductController(t)
		productService.EXPECT().
			List(gomock.Any(), activeShop.ID, gomock.Any()).
			Return(nil, domain.ErrInvalidProductListQuery)

		rec := doRequest(newProductRouter(t, productController, activeShop), http.MethodGet, "/products?category_id=2&uncategorized=true", "Bearer session-token", "")

		requireStatus(t, rec, http.StatusBadRequest)
		requireError(t, rec, domain.ErrInvalidProductListQuery)
	})

	t.Run("returns 500 on service failure", func(t *testing.T) {
		productController, productService := newTestProductController(t)
		productService.EXPECT().List(gomock.Any(), activeShop.ID, gomock.Any()).Return(nil, errors.New("database is down"))

		rec := doRequest(newProductRouter(t, productController, activeShop), http.MethodGet, "/products", "Bearer session-token", "")

		requireStatus(t, rec, http.StatusInternalServerError)
		requireError(t, rec, domain.ErrInternalServer)
	})
}

func TestProductGet(t *testing.T) {
	activeShop := &shopdomain.Shop{ID: 7, Username: testShopUsername, Status: shopdomain.ShopStatusActive}

	t.Run("returns the product", func(t *testing.T) {
		productController, productService := newTestProductController(t)
		productService.EXPECT().Get(gomock.Any(), activeShop.ID, 1).Return(newTestProductSummary(), nil)

		rec := doRequest(newProductRouter(t, productController, activeShop), http.MethodGet, "/products/1", "Bearer session-token", "")

		requireStatus(t, rec, http.StatusOK)

		var body producthttp.ProductResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode product response: %v", err)
		}
		if body.ID != 1 || body.Name != "T-shirt" {
			t.Fatalf("product = %+v, want T-shirt with id 1", body)
		}
	})

	t.Run("rejects a malformed product id", func(t *testing.T) {
		for _, productID := range []string{"abc", "0", "-1"} {
			t.Run(productID, func(t *testing.T) {
				productController, _ := newTestProductController(t)

				rec := doRequest(newProductRouter(t, productController, activeShop), http.MethodGet, "/products/"+productID, "Bearer session-token", "")

				requireStatus(t, rec, http.StatusBadRequest)
				requireError(t, rec, domain.ErrInvalidProductID)
			})
		}
	})

	t.Run("maps service errors", func(t *testing.T) {
		tests := []struct {
			name         string
			serviceError error
			wantStatus   int
			wantError    error
		}{
			{"unknown or foreign product", domain.ErrProductNotFound, http.StatusNotFound, domain.ErrProductNotFound},
			{"service failure", errors.New("database is down"), http.StatusInternalServerError, domain.ErrInternalServer},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				productController, productService := newTestProductController(t)
				productService.EXPECT().
					Get(gomock.Any(), activeShop.ID, 1).
					Return(nil, fmt.Errorf("service: %w", tt.serviceError))

				rec := doRequest(newProductRouter(t, productController, activeShop), http.MethodGet, "/products/1", "Bearer session-token", "")

				requireStatus(t, rec, tt.wantStatus)
				requireError(t, rec, tt.wantError)
			})
		}
	})
}

func TestProductCreate(t *testing.T) {
	activeShop := &shopdomain.Shop{ID: 7, Username: testShopUsername, Status: shopdomain.ShopStatusActive}
	body := `{"name":"T-shirt","description":"Cotton T-shirt","category_id":2,"status":"on_shelf"}`

	t.Run("returns the created product", func(t *testing.T) {
		productController, productService := newTestProductController(t)
		productService.EXPECT().
			Create(gomock.Any(), activeShop.ID, gomock.Any()).
			DoAndReturn(func(_ context.Context, _ int, input application.CreateProductInput) (*application.ProductSummary, error) {
				if input.Status != domain.ProductStatusOnShelf || input.CategoryID == nil || *input.CategoryID != 2 {
					t.Fatalf("input = %+v, want on_shelf in category 2", input)
				}
				return newTestProductSummary(), nil
			})

		rec := doRequest(newProductRouter(t, productController, activeShop), http.MethodPost, "/products", "Bearer session-token", body)

		requireStatus(t, rec, http.StatusCreated)

		var response producthttp.ProductResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
			t.Fatalf("decode product response: %v", err)
		}
		if response.ID != 1 {
			t.Fatalf("product ID = %d, want 1", response.ID)
		}
	})

	t.Run("rejects malformed json", func(t *testing.T) {
		productController, _ := newTestProductController(t)

		rec := doRequest(newProductRouter(t, productController, activeShop), http.MethodPost, "/products", "Bearer session-token", `{bad`)

		requireStatus(t, rec, http.StatusBadRequest)
		requireError(t, rec, domain.ErrInvalidJsonFormat)
	})

	t.Run("rejects an invalid payload", func(t *testing.T) {
		payloads := map[string]string{
			"missing name":         `{"description":"Cotton T-shirt"}`,
			"empty name":           `{"name":""}`,
			"name too long":        fmt.Sprintf(`{"name":%q}`, strings.Repeat("n", 101)),
			"description too long": fmt.Sprintf(`{"name":"T-shirt","description":%q}`, strings.Repeat("d", 5001)),
			"unknown status":       `{"name":"T-shirt","status":"sold_out"}`,
		}
		for name, payload := range payloads {
			t.Run(name, func(t *testing.T) {
				productController, _ := newTestProductController(t)

				rec := doRequest(newProductRouter(t, productController, activeShop), http.MethodPost, "/products", "Bearer session-token", payload)

				requireStatus(t, rec, http.StatusBadRequest)
				requireError(t, rec, domain.ErrInvalidJsonFormat)
			})
		}
	})

	t.Run("maps service errors", func(t *testing.T) {
		tests := []struct {
			name         string
			serviceError error
			wantStatus   int
			wantError    error
		}{
			{"invalid category", domain.ErrInvalidCategoryID, http.StatusBadRequest, domain.ErrInvalidCategoryID},
			{"description too long", domain.ErrInvalidProductDescription, http.StatusBadRequest, domain.ErrInvalidProductDescription},
			{"service failure", errors.New("database is down"), http.StatusInternalServerError, domain.ErrInternalServer},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				productController, productService := newTestProductController(t)
				productService.EXPECT().
					Create(gomock.Any(), activeShop.ID, gomock.Any()).
					Return(nil, fmt.Errorf("service: %w", tt.serviceError))

				rec := doRequest(newProductRouter(t, productController, activeShop), http.MethodPost, "/products", "Bearer session-token", body)

				requireStatus(t, rec, tt.wantStatus)
				requireError(t, rec, tt.wantError)
			})
		}
	})
}

func TestProductUpdate(t *testing.T) {
	activeShop := &shopdomain.Shop{ID: 7, Username: testShopUsername, Status: shopdomain.ShopStatusActive}
	body := `{"name":"Hoodie","description":"Warm hoodie","category_id":null,"status":"off_shelf"}`

	t.Run("returns the updated product", func(t *testing.T) {
		productController, productService := newTestProductController(t)
		productService.EXPECT().
			Update(gomock.Any(), activeShop.ID, 1, gomock.Any()).
			DoAndReturn(func(_ context.Context, _ int, _ int, input application.UpdateProductInput) (*application.ProductSummary, error) {
				if input.Status != domain.ProductStatusOffShelf || input.CategoryID != nil {
					t.Fatalf("input = %+v, want off_shelf without a category", input)
				}
				updated := newTestProductSummary()
				updated.Name = input.Name
				updated.Status = domain.ProductStatusOffShelf
				return updated, nil
			})

		rec := doRequest(newProductRouter(t, productController, activeShop), http.MethodPatch, "/products/1", "Bearer session-token", body)

		requireStatus(t, rec, http.StatusOK)

		var response producthttp.ProductResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
			t.Fatalf("decode product response: %v", err)
		}
		if response.Name != "Hoodie" || response.Status != "off_shelf" {
			t.Fatalf("product = %+v, want updated product", response)
		}
	})

	t.Run("rejects a malformed product id", func(t *testing.T) {
		productController, _ := newTestProductController(t)

		rec := doRequest(newProductRouter(t, productController, activeShop), http.MethodPatch, "/products/abc", "Bearer session-token", body)

		requireStatus(t, rec, http.StatusBadRequest)
		requireError(t, rec, domain.ErrInvalidProductID)
	})

	t.Run("rejects malformed json", func(t *testing.T) {
		productController, _ := newTestProductController(t)

		rec := doRequest(newProductRouter(t, productController, activeShop), http.MethodPatch, "/products/1", "Bearer session-token", `{bad`)

		requireStatus(t, rec, http.StatusBadRequest)
		requireError(t, rec, domain.ErrInvalidJsonFormat)
	})

	t.Run("rejects an invalid payload", func(t *testing.T) {
		payloads := map[string]string{
			"missing name":         `{"status":"off_shelf"}`,
			"missing status":       `{"name":"Hoodie"}`,
			"description too long": fmt.Sprintf(`{"name":"Hoodie","description":%q,"status":"off_shelf"}`, strings.Repeat("d", 5001)),
			"unknown status":       `{"name":"Hoodie","status":"sold_out"}`,
		}
		for name, payload := range payloads {
			t.Run(name, func(t *testing.T) {
				productController, _ := newTestProductController(t)

				rec := doRequest(newProductRouter(t, productController, activeShop), http.MethodPatch, "/products/1", "Bearer session-token", payload)

				requireStatus(t, rec, http.StatusBadRequest)
				requireError(t, rec, domain.ErrInvalidJsonFormat)
			})
		}
	})

	t.Run("maps service errors", func(t *testing.T) {
		tests := []struct {
			name         string
			serviceError error
			wantStatus   int
			wantError    error
		}{
			{"unknown or foreign product", domain.ErrProductNotFound, http.StatusNotFound, domain.ErrProductNotFound},
			{"invalid category", domain.ErrInvalidCategoryID, http.StatusBadRequest, domain.ErrInvalidCategoryID},
			{"description too long", domain.ErrInvalidProductDescription, http.StatusBadRequest, domain.ErrInvalidProductDescription},
			{"service failure", errors.New("database is down"), http.StatusInternalServerError, domain.ErrInternalServer},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				productController, productService := newTestProductController(t)
				productService.EXPECT().
					Update(gomock.Any(), activeShop.ID, 1, gomock.Any()).
					Return(nil, fmt.Errorf("service: %w", tt.serviceError))

				rec := doRequest(newProductRouter(t, productController, activeShop), http.MethodPatch, "/products/1", "Bearer session-token", body)

				requireStatus(t, rec, tt.wantStatus)
				requireError(t, rec, tt.wantError)
			})
		}
	})
}

func TestProductDelete(t *testing.T) {
	activeShop := &shopdomain.Shop{ID: 7, Username: testShopUsername, Status: shopdomain.ShopStatusActive}

	t.Run("deletes the product", func(t *testing.T) {
		productController, productService := newTestProductController(t)
		productService.EXPECT().Delete(gomock.Any(), activeShop.ID, 1).Return(nil)

		rec := doRequest(newProductRouter(t, productController, activeShop), http.MethodDelete, "/products/1", "Bearer session-token", "")

		requireStatus(t, rec, http.StatusNoContent)
		if rec.Body.Len() != 0 {
			t.Fatalf("body = %q, want empty", rec.Body.String())
		}
	})

	t.Run("rejects a malformed product id", func(t *testing.T) {
		productController, _ := newTestProductController(t)

		rec := doRequest(newProductRouter(t, productController, activeShop), http.MethodDelete, "/products/abc", "Bearer session-token", "")

		requireStatus(t, rec, http.StatusBadRequest)
		requireError(t, rec, domain.ErrInvalidProductID)
	})

	t.Run("maps service errors", func(t *testing.T) {
		tests := []struct {
			name         string
			serviceError error
			wantStatus   int
			wantError    error
		}{
			{"unknown or foreign product", domain.ErrProductNotFound, http.StatusNotFound, domain.ErrProductNotFound},
			{"service failure", errors.New("database is down"), http.StatusInternalServerError, domain.ErrInternalServer},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				productController, productService := newTestProductController(t)
				productService.EXPECT().
					Delete(gomock.Any(), activeShop.ID, 1).
					Return(fmt.Errorf("service: %w", tt.serviceError))

				rec := doRequest(newProductRouter(t, productController, activeShop), http.MethodDelete, "/products/1", "Bearer session-token", "")

				requireStatus(t, rec, tt.wantStatus)
				requireError(t, rec, tt.wantError)
			})
		}
	})
}
