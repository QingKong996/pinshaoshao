package interfaces

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"pinshaoshao/internal/feature/inventory/domain"

	"pinshaoshao/internal/feature/inventory/application"
	"pinshaoshao/internal/http/authctx"
	"pinshaoshao/internal/http/httpx"

	"github.com/gin-gonic/gin"
)

// InventoryService is the inventory service surface the controller depends on.
type InventoryService interface {
	List(ctx context.Context, shopID int) ([]domain.InventoryItem, error)
	Update(ctx context.Context, shopID int, skuID int, input application.UpdateInventoryInput) (*domain.InventoryItem, error)
}

type InventoryController struct {
	inventoryService InventoryService
}

func NewInventoryController(inventoryService InventoryService) *InventoryController {
	return &InventoryController{inventoryService: inventoryService}
}

// List returns the inventory of the authenticated shop.
//
// @Summary     List merchant inventory
// @Description List every inventory record of the authenticated shop ordered by available stock; disabled SKUs are flagged.
// @Tags        Merchant Inventory
// @Produce     json
// @Success     200 {array} InventoryItemResponse
// @Failure     401 {object} httpx.ErrorResponse
// @Failure     403 {object} httpx.ErrorResponse
// @Failure     500 {object} httpx.ErrorResponse
// @Security    BearerAuth
// @Router      /merchant/inventory [get]
func (c *InventoryController) List(ctx *gin.Context) {
	items, err := c.inventoryService.List(ctx.Request.Context(), authctx.MustShopID(ctx))
	if err != nil {
		slog.ErrorContext(ctx.Request.Context(), "list inventory", "error", err)
		ctx.JSON(http.StatusInternalServerError, httpx.ErrorResponse{
			Error: domain.ErrInternalServer.Error(),
		})
		return
	}

	response := make([]InventoryItemResponse, 0, len(items))
	for i := range items {
		response = append(response, newInventoryItemResponse(&items[i]))
	}
	ctx.JSON(http.StatusOK, response)
}

// Update sets the total stock of an inventory record.
//
// @Summary     Update merchant inventory
// @Description Set the total stock of an inventory record. The supplied version must match the current inventory version.
// @Tags        Merchant Inventory
// @Accept      json
// @Produce     json
// @Param       skuID path int true "SKU ID"
// @Param       request body UpdateInventoryRequest true "Inventory total and version"
// @Success     200 {object} InventoryItemResponse
// @Failure     400 {object} httpx.ErrorResponse
// @Failure     401 {object} httpx.ErrorResponse
// @Failure     403 {object} httpx.ErrorResponse
// @Failure     404 {object} httpx.ErrorResponse
// @Failure     409 {object} httpx.ErrorResponse "Version conflict or total stock below frozen stock"
// @Failure     500 {object} httpx.ErrorResponse
// @Security    BearerAuth
// @Router      /merchant/inventory/{skuID} [patch]
func (c *InventoryController) Update(ctx *gin.Context) {
	skuID, ok := httpx.PathID(ctx, "skuID")
	if !ok {
		ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{
			Error: domain.ErrInvalidSKUID.Error(),
		})
		return
	}

	var req UpdateInventoryRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{
			Error: domain.ErrInvalidInventoryUpdate.Error(),
		})
		return
	}

	item, err := c.inventoryService.Update(ctx.Request.Context(), authctx.MustShopID(ctx), skuID, application.UpdateInventoryInput{
		TotalStock: *req.TotalStock,
		Version:    *req.Version,
	})
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrInvalidInventoryUpdate):
			ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{
				Error: domain.ErrInvalidInventoryUpdate.Error(),
			})
		case errors.Is(err, domain.ErrInventoryItemNotFound):
			ctx.JSON(http.StatusNotFound, httpx.ErrorResponse{
				Error: domain.ErrInventoryItemNotFound.Error(),
			})
		case errors.Is(err, domain.ErrInventoryVersion):
			ctx.JSON(http.StatusConflict, httpx.ErrorResponse{
				Error: domain.ErrInventoryVersion.Error(),
			})
		case errors.Is(err, domain.ErrInventoryBelowFrozen):
			ctx.JSON(http.StatusConflict, httpx.ErrorResponse{
				Error: domain.ErrInventoryBelowFrozen.Error(),
			})
		default:
			slog.ErrorContext(ctx.Request.Context(), "update inventory", "sku_id", skuID, "error", err)
			ctx.JSON(http.StatusInternalServerError, httpx.ErrorResponse{
				Error: domain.ErrInternalServer.Error(),
			})
		}
		return
	}

	ctx.JSON(http.StatusOK, newInventoryItemResponse(item))
}

func newInventoryItemResponse(item *domain.InventoryItem) InventoryItemResponse {
	return InventoryItemResponse{
		SKUID:          item.SKUID,
		ProductID:      item.ProductID,
		ProductName:    item.ProductName,
		CategoryID:     item.CategoryID,
		CategoryName:   item.CategoryName,
		Specs:          item.Specs,
		PriceCents:     item.PriceCents,
		TotalStock:     item.TotalStock,
		FrozenStock:    item.FrozenStock,
		AvailableStock: item.AvailableStock(),
		Version:        item.Version,
		IsEnabled:      item.IsEnabled,
		UpdatedAt:      item.UpdatedAt,
	}
}
