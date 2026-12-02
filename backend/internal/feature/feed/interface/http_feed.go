package interfaces

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"pinshaoshao/internal/feature/feed/application"

	"pinshaoshao/internal/http/authctx"
	"pinshaoshao/internal/http/httpx"

	"github.com/gin-gonic/gin"
)

type FeedService interface {
	List(ctx context.Context, userID int, page int, pageSize int, afterProductID int) (*application.FeedResult, error)
	Get(ctx context.Context, productID int) (*application.ProductDetail, error)
}

type FeedController struct {
	feedService FeedService
}

func NewFeedController(feedService FeedService) *FeedController {
	return &FeedController{feedService: feedService}
}

// List returns a seeded page of available products for the authenticated buyer.
//
// @Summary     List the buyer feed
// @Description List in-stock, on-shelf products personalized by the authenticated buyer ID.
// @Tags        Feed
// @Produce     json
// @Param       page query int false "Page number" default(1)
// @Param       page_size query int false "Page size" default(20)
// @Success     200 {object} FeedListResponse
// @Failure     400 {object} httpx.ErrorResponse
// @Failure     401 {object} httpx.ErrorResponse
// @Failure     403 {object} httpx.ErrorResponse
// @Failure     500 {object} httpx.ErrorResponse
// @Security    BearerAuth
// @Router      /feed [get]
func (c *FeedController) List(ctx *gin.Context) {
	var req ListFeedQuery
	if err := ctx.ShouldBindQuery(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{
			Error: application.ErrInvalidFeedQuery.Error(),
		})
		return
	}

	page := 0
	if req.Page != nil {
		page = *req.Page
	}
	pageSize := 0
	if req.PageSize != nil {
		pageSize = *req.PageSize
	}
	afterProductID := 0
	if req.AfterProductID != nil {
		afterProductID = *req.AfterProductID
	}

	result, err := c.feedService.List(
		ctx.Request.Context(),
		authctx.MustUserID(ctx),
		page,
		pageSize,
		afterProductID,
	)
	if err != nil {
		if errors.Is(err, application.ErrInvalidFeedQuery) {
			ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{
				Error: application.ErrInvalidFeedQuery.Error(),
			})
			return
		}
		slog.ErrorContext(ctx.Request.Context(), "list feed", "error", err)
		ctx.JSON(http.StatusInternalServerError, httpx.ErrorResponse{
			Error: application.ErrInternalServer.Error(),
		})
		return
	}

	items := make([]FeedItemResponse, 0, len(result.Items))
	for i := range result.Items {
		items = append(items, newFeedItemResponse(&result.Items[i]))
	}
	totalPages := 0
	if result.PageSize > 0 {
		totalPages = int((result.Total + int64(result.PageSize) - 1) / int64(result.PageSize))
	}

	ctx.JSON(http.StatusOK, FeedListResponse{
		Items:         items,
		Page:          result.Page,
		PageSize:      result.PageSize,
		Total:         result.Total,
		TotalPages:    totalPages,
		NextProductID: result.NextProductID,
	})
}

// Get returns an on-shelf product with every SKU for the authenticated buyer.
//
// @Summary     Get a buyer product
// @Description Return an on-shelf product with all of its SKUs, specifications, prices and stock status.
// @Tags        Feed
// @Produce     json
// @Param       productID path int true "Product ID"
// @Success     200 {object} ProductDetailResponse
// @Failure     400 {object} httpx.ErrorResponse
// @Failure     401 {object} httpx.ErrorResponse
// @Failure     403 {object} httpx.ErrorResponse
// @Failure     404 {object} httpx.ErrorResponse
// @Failure     500 {object} httpx.ErrorResponse
// @Security    BearerAuth
// @Router      /products/{productID} [get]
func (c *FeedController) Get(ctx *gin.Context) {
	productID, err := strconv.Atoi(ctx.Param("productID"))
	if err != nil || productID <= 0 {
		ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{
			Error: application.ErrInvalidProductID.Error(),
		})
		return
	}

	product, err := c.feedService.Get(ctx.Request.Context(), productID)
	if err != nil {
		switch {
		case errors.Is(err, application.ErrInvalidProductID):
			ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{
				Error: application.ErrInvalidProductID.Error(),
			})
		case errors.Is(err, application.ErrProductNotFound):
			ctx.JSON(http.StatusNotFound, httpx.ErrorResponse{
				Error: application.ErrProductNotFound.Error(),
			})
		default:
			slog.ErrorContext(ctx.Request.Context(), "get product detail", "product_id", productID, "error", err)
			ctx.JSON(http.StatusInternalServerError, httpx.ErrorResponse{
				Error: application.ErrInternalServer.Error(),
			})
		}
		return
	}

	ctx.JSON(http.StatusOK, newProductDetailResponse(product))
}

func newFeedItemResponse(item *application.FeedItem) FeedItemResponse {
	return FeedItemResponse{
		ID:            item.ID,
		ShopID:        item.ShopID,
		ShopName:      item.ShopName,
		Name:          item.Name,
		Description:   item.Description,
		CategoryName:  item.CategoryName,
		MinPriceCents: item.MinPriceCents,
		MaxPriceCents: item.MaxPriceCents,
	}
}

func newProductDetailResponse(product *application.ProductDetail) ProductDetailResponse {
	skus := make([]ProductDetailSKUResponse, 0, len(product.SKUs))
	for i := range product.SKUs {
		sku := &product.SKUs[i]
		skus = append(skus, ProductDetailSKUResponse{
			ID:         sku.ID,
			Specs:      sku.Specs,
			PriceCents: sku.PriceCents,
			IsEnabled:  sku.IsEnabled,
			InStock:    sku.InStock(),
		})
	}

	return ProductDetailResponse{
		ID:           product.ID,
		ShopID:       product.ShopID,
		ShopName:     product.ShopName,
		Name:         product.Name,
		Description:  product.Description,
		CategoryName: product.CategoryName,
		SKUs:         skus,
	}
}
