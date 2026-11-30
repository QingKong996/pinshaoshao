package controller_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"testing"

	shopmodule "pinshaoshao/internal/feature/shop"
	"pinshaoshao/internal/feature/shop/apperr"
	shopcontroller "pinshaoshao/internal/feature/shop/controller"
	"pinshaoshao/internal/feature/shop/dto"
	"pinshaoshao/internal/feature/shop/model"

	"github.com/gin-gonic/gin"
)

type stubDashboardQuery struct {
	fn func(ctx context.Context, shopID int) (*model.DashboardStats, error)
}

func (s stubDashboardQuery) GetDashboardStats(ctx context.Context, shopID int) (*model.DashboardStats, error) {
	return s.fn(ctx, shopID)
}

func newDashboardRouter(t *testing.T, dashboardController *shopcontroller.DashboardController, shop *model.Shop) *gin.Engine {
	t.Helper()

	gin.SetMode(gin.TestMode)

	r := gin.New()
	protected := r.Group("")
	protected.Use(shopmodule.AuthMiddleware(stubShopAuthenticator{shop: shop}))
	protected.GET("/dashboard", dashboardController.Overview)
	return r
}

func TestDashboardOverview(t *testing.T) {
	activeShop := &model.Shop{ID: 7, Username: testShopUsername, Status: model.ShopStatusActive}

	t.Run("returns the dashboard", func(t *testing.T) {
		dashboardController := shopcontroller.NewDashboardController(stubDashboardQuery{
			fn: func(_ context.Context, shopID int) (*model.DashboardStats, error) {
				if shopID != activeShop.ID {
					t.Fatalf("shopID = %d, want %d", shopID, activeShop.ID)
				}
				return &model.DashboardStats{
					ProductCount:        12,
					OnShelfProductCount: 8,
					SKUCount:            34,
					CategoryCount:       4,
					TotalStock:          500,
					InventoryValueCents: 123456,
					OutOfStockSKUCount:  1,
				}, nil
			},
		})

		rec := doRequest(newDashboardRouter(t, dashboardController, activeShop), http.MethodGet, "/dashboard", "Bearer session-token", "")

		requireStatus(t, rec, http.StatusOK)

		var body dto.DashboardResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode dashboard response: %v", err)
		}
		if body.ProductCount != 12 || body.OnShelfProductCount != 8 || body.SKUCount != 34 || body.CategoryCount != 4 {
			t.Fatalf("dashboard = %+v, want counters", body)
		}
		if body.TotalStock != 500 || body.InventoryValueCents != 123456 {
			t.Fatalf("dashboard = %+v, want stock counters", body)
		}
		if body.OutOfStockSKUCount != 1 {
			t.Fatalf("out of stock count = %d, want 1", body.OutOfStockSKUCount)
		}
	})

	t.Run("returns 500 on query failure", func(t *testing.T) {
		dashboardController := shopcontroller.NewDashboardController(stubDashboardQuery{
			fn: func(context.Context, int) (*model.DashboardStats, error) {
				return nil, errors.New("database is down")
			},
		})

		rec := doRequest(newDashboardRouter(t, dashboardController, activeShop), http.MethodGet, "/dashboard", "Bearer session-token", "")

		requireStatus(t, rec, http.StatusInternalServerError)
		requireError(t, rec, apperr.ErrInternalServer)
	})
}
