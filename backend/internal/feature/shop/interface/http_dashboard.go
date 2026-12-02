package interfaces

import (
	"context"
	"log/slog"
	"net/http"
	"pinshaoshao/internal/feature/shop/application"

	"pinshaoshao/internal/http/authctx"
	"pinshaoshao/internal/http/httpx"

	"pinshaoshao/internal/money"

	"github.com/gin-gonic/gin"
)

// DashboardQuery is the read-model query the dashboard controller depends on.
type DashboardQuery interface {
	GetDashboardStats(ctx context.Context, shopID int) (*application.DashboardStats, error)
}

type DashboardController struct {
	dashboardQuery DashboardQuery
}

func NewDashboardController(dashboardQuery DashboardQuery) *DashboardController {
	return &DashboardController{dashboardQuery: dashboardQuery}
}

// Overview returns the dashboard of the authenticated shop.
//
// @Summary     Get merchant dashboard overview
// @Description Return the product, SKU, category and inventory counters of the authenticated shop.
// @Tags        Merchant Dashboard
// @Produce     json
// @Success     200 {object} DashboardResponse
// @Failure     401 {object} httpx.ErrorResponse
// @Failure     403 {object} httpx.ErrorResponse
// @Failure     500 {object} httpx.ErrorResponse
// @Security    BearerAuth
// @Router      /merchant/dashboard [get]
func (c *DashboardController) Overview(ctx *gin.Context) {
	stats, err := c.dashboardQuery.GetDashboardStats(ctx.Request.Context(), authctx.MustShopID(ctx))
	if err != nil {
		slog.ErrorContext(ctx.Request.Context(), "get dashboard overview", "error", err)
		ctx.JSON(http.StatusInternalServerError, httpx.ErrorResponse{
			Error: httpx.InternalServerMessage,
		})
		return
	}

	ctx.JSON(http.StatusOK, DashboardResponse{
		ProductCount:        stats.ProductCount,
		OnShelfProductCount: stats.OnShelfProductCount,
		SKUCount:            stats.SKUCount,
		CategoryCount:       stats.CategoryCount,
		TotalStock:          stats.TotalStock,
		InventoryValueCents: money.Cents(stats.InventoryValueCents),
		OutOfStockSKUCount:  stats.OutOfStockSKUCount,
	})
}
