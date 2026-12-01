package interfaces

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"pinshaoshao/internal/feature/admin/application"

	"pinshaoshao/internal/feature/admin/domain"

	"pinshaoshao/internal/http/authctx"
	"pinshaoshao/internal/http/httpx"

	"github.com/gin-gonic/gin"
)

type AdminService interface {
	Login(ctx context.Context, username string, password string) (string, error)
	Logout(ctx context.Context, token string) error
	ListUsers(ctx context.Context, filter application.ListFilter) (*application.Page[application.User], error)
	UpdateUserStatus(ctx context.Context, userID int, status string) error
	ListShops(ctx context.Context, filter application.ListFilter) (*application.Page[application.Shop], error)
	GetShop(ctx context.Context, shopID int) (*application.Shop, error)
	UpdateShopStatus(ctx context.Context, shopID int, status string) error
	ListShopCategories(ctx context.Context, shopID int) ([]application.Category, error)
	ListShopProducts(ctx context.Context, shopID int, filter application.ProductFilter) (*application.Page[application.Product], error)
	ListShopInventory(ctx context.Context, shopID int, filter application.InventoryFilter) (*application.Page[application.InventoryItem], error)
}

type AdminController struct {
	service AdminService
}

func NewAdminController(service AdminService) *AdminController {
	return &AdminController{service: service}
}

func (c *AdminController) Login(ctx *gin.Context) {
	ctx.Header("Cache-Control", "no-store")
	ctx.Header("Pragma", "no-cache")

	var req LoginRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{Error: httpx.InvalidJSONMessage})
		return
	}

	token, err := c.service.Login(ctx.Request.Context(), req.Username, req.Password)
	if err != nil {
		if errors.Is(err, domain.ErrInvalidCredentials) {
			ctx.JSON(http.StatusUnauthorized, httpx.ErrorResponse{Error: domain.ErrInvalidCredentials.Error()})
			return
		}
		slog.ErrorContext(ctx.Request.Context(), "admin login", "error", err)
		ctx.JSON(http.StatusInternalServerError, httpx.ErrorResponse{Error: httpx.InternalServerMessage})
		return
	}
	ctx.JSON(http.StatusOK, httpx.TokenResponse{Token: token})
}

func (c *AdminController) Logout(ctx *gin.Context) {
	token := authctx.MustToken(ctx, authctx.AdminTokenKey, "controller.AdminController.Logout: route is not protected by AdminAuth")
	httpx.Logout(ctx, token, c.service.Logout)
}

func (c *AdminController) ListUsers(ctx *gin.Context) {
	var query ListQuery
	if err := ctx.ShouldBindQuery(&query); err != nil {
		writeInvalidQuery(ctx)
		return
	}

	page, err := c.service.ListUsers(ctx.Request.Context(), application.ListFilter{
		Search:   query.Search,
		Status:   query.Status,
		Page:     intValue(query.Page),
		PageSize: intValue(query.PageSize),
	})
	if err != nil {
		writeAdminError(ctx, "list users", err)
		return
	}

	items := make([]UserResponse, 0, len(page.Items))
	for _, user := range page.Items {
		items = append(items, newUserResponse(user))
	}
	ctx.JSON(http.StatusOK, httpx.NewPageResponse(items, page.Page, page.PageSize, page.Total))
}

func (c *AdminController) UpdateUserStatus(ctx *gin.Context) {
	userID, ok := httpx.PathID(ctx, "userID")
	if !ok {
		ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{Error: domain.ErrInvalidStatus.Error()})
		return
	}

	var req UpdateStatusRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		writeInvalidQuery(ctx)
		return
	}
	if err := c.service.UpdateUserStatus(ctx.Request.Context(), userID, req.Status); err != nil {
		writeAdminError(ctx, "update user status", err)
		return
	}
	ctx.Status(http.StatusNoContent)
}

func (c *AdminController) ListShops(ctx *gin.Context) {
	var query ListQuery
	if err := ctx.ShouldBindQuery(&query); err != nil {
		writeInvalidQuery(ctx)
		return
	}

	page, err := c.service.ListShops(ctx.Request.Context(), application.ListFilter{
		Search:   query.Search,
		Status:   query.Status,
		Page:     intValue(query.Page),
		PageSize: intValue(query.PageSize),
	})
	if err != nil {
		writeAdminError(ctx, "list shops", err)
		return
	}

	items := make([]ShopResponse, 0, len(page.Items))
	for _, shop := range page.Items {
		items = append(items, newShopResponse(shop))
	}
	ctx.JSON(http.StatusOK, httpx.NewPageResponse(items, page.Page, page.PageSize, page.Total))
}

func (c *AdminController) GetShop(ctx *gin.Context) {
	shopID, ok := httpx.PathID(ctx, "shopID")
	if !ok {
		ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{Error: domain.ErrShopNotFound.Error()})
		return
	}

	shop, err := c.service.GetShop(ctx.Request.Context(), shopID)
	if err != nil {
		writeAdminError(ctx, "get shop", err)
		return
	}
	ctx.JSON(http.StatusOK, newShopResponse(*shop))
}

func (c *AdminController) UpdateShopStatus(ctx *gin.Context) {
	shopID, ok := httpx.PathID(ctx, "shopID")
	if !ok {
		ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{Error: domain.ErrInvalidStatus.Error()})
		return
	}

	var req UpdateStatusRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		writeInvalidQuery(ctx)
		return
	}
	if err := c.service.UpdateShopStatus(ctx.Request.Context(), shopID, req.Status); err != nil {
		writeAdminError(ctx, "update shop status", err)
		return
	}
	ctx.Status(http.StatusNoContent)
}

func (c *AdminController) ListShopCategories(ctx *gin.Context) {
	shopID, ok := httpx.PathID(ctx, "shopID")
	if !ok {
		ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{Error: domain.ErrShopNotFound.Error()})
		return
	}

	categories, err := c.service.ListShopCategories(ctx.Request.Context(), shopID)
	if err != nil {
		writeAdminError(ctx, "list shop categories", err)
		return
	}

	items := make([]CategoryResponse, 0, len(categories))
	for _, category := range categories {
		items = append(items, newCategoryResponse(category))
	}
	ctx.JSON(http.StatusOK, items)
}

func (c *AdminController) ListShopProducts(ctx *gin.Context) {
	shopID, ok := httpx.PathID(ctx, "shopID")
	if !ok {
		ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{Error: domain.ErrShopNotFound.Error()})
		return
	}

	var query ProductListQuery
	if err := ctx.ShouldBindQuery(&query); err != nil {
		writeInvalidQuery(ctx)
		return
	}
	page, err := c.service.ListShopProducts(ctx.Request.Context(), shopID, application.ProductFilter{
		Search:     query.Search,
		Status:     query.Status,
		CategoryID: query.CategoryID,
		Page:       intValue(query.Page),
		PageSize:   intValue(query.PageSize),
	})
	if err != nil {
		writeAdminError(ctx, "list shop products", err)
		return
	}

	items := make([]AdminProductResponse, 0, len(page.Items))
	for _, product := range page.Items {
		items = append(items, newProductResponse(product))
	}
	ctx.JSON(http.StatusOK, httpx.NewPageResponse(items, page.Page, page.PageSize, page.Total))
}

func (c *AdminController) ListShopInventory(ctx *gin.Context) {
	shopID, ok := httpx.PathID(ctx, "shopID")
	if !ok {
		ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{Error: domain.ErrShopNotFound.Error()})
		return
	}

	var query InventoryListQuery
	if err := ctx.ShouldBindQuery(&query); err != nil {
		writeInvalidQuery(ctx)
		return
	}
	page, err := c.service.ListShopInventory(ctx.Request.Context(), shopID, application.InventoryFilter{
		Search:   query.Search,
		Page:     intValue(query.Page),
		PageSize: intValue(query.PageSize),
	})
	if err != nil {
		writeAdminError(ctx, "list shop inventory", err)
		return
	}

	items := make([]AdminInventoryItemResponse, 0, len(page.Items))
	for _, item := range page.Items {
		items = append(items, newInventoryItemResponse(item))
	}
	ctx.JSON(http.StatusOK, httpx.NewPageResponse(items, page.Page, page.PageSize, page.Total))
}

func writeAdminError(ctx *gin.Context, operation string, err error) {
	switch {
	case errors.Is(err, domain.ErrInvalidListQuery), errors.Is(err, domain.ErrInvalidStatus):
		ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{Error: err.Error()})
	case errors.Is(err, domain.ErrUserNotFound):
		ctx.JSON(http.StatusNotFound, httpx.ErrorResponse{Error: domain.ErrUserNotFound.Error()})
	case errors.Is(err, domain.ErrShopNotFound):
		ctx.JSON(http.StatusNotFound, httpx.ErrorResponse{Error: domain.ErrShopNotFound.Error()})
	default:
		slog.ErrorContext(ctx.Request.Context(), operation, "error", err)
		ctx.JSON(http.StatusInternalServerError, httpx.ErrorResponse{Error: httpx.InternalServerMessage})
	}
}

func writeInvalidQuery(ctx *gin.Context) {
	ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{Error: domain.ErrInvalidListQuery.Error()})
}

func intValue(value *int) int {
	if value == nil {
		return 0
	}
	return *value
}

func newUserResponse(user application.User) UserResponse {
	return UserResponse{
		ID:        user.ID,
		Username:  user.Username,
		Email:     user.Email,
		Status:    user.Status,
		CreatedAt: user.CreatedAt,
		UpdatedAt: user.UpdatedAt,
	}
}

func newShopResponse(shop application.Shop) ShopResponse {
	return ShopResponse{
		ID:                  shop.ID,
		Username:            shop.Username,
		Name:                shop.Name,
		Description:         shop.Description,
		Email:               shop.Email,
		Status:              shop.Status,
		ProductCount:        shop.ProductCount,
		OnShelfProductCount: shop.OnShelfProductCount,
		SKUCount:            shop.SKUCount,
		CreatedAt:           shop.CreatedAt,
		UpdatedAt:           shop.UpdatedAt,
	}
}

func newCategoryResponse(category application.Category) CategoryResponse {
	return CategoryResponse{
		ID:           category.ID,
		Name:         category.Name,
		ProductCount: category.ProductCount,
		CreatedAt:    category.CreatedAt,
		UpdatedAt:    category.UpdatedAt,
	}
}

func newProductResponse(product application.Product) AdminProductResponse {
	return AdminProductResponse{
		ID:             product.ID,
		Name:           product.Name,
		Description:    product.Description,
		Status:         product.Status,
		CategoryID:     product.CategoryID,
		CategoryName:   product.CategoryName,
		SKUCount:       product.SKUCount,
		MinPriceCents:  product.MinPriceCents,
		MaxPriceCents:  product.MaxPriceCents,
		TotalStock:     product.TotalStock,
		AvailableStock: product.AvailableStock,
		CreatedAt:      product.CreatedAt,
		UpdatedAt:      product.UpdatedAt,
	}
}

func newInventoryItemResponse(item application.InventoryItem) AdminInventoryItemResponse {
	return AdminInventoryItemResponse{
		SKUID:          item.SKUID,
		ProductID:      item.ProductID,
		ProductName:    item.ProductName,
		ProductStatus:  item.ProductStatus,
		CategoryID:     item.CategoryID,
		CategoryName:   item.CategoryName,
		Specs:          item.Specs,
		PriceCents:     item.PriceCents,
		TotalStock:     item.TotalStock,
		FrozenStock:    item.FrozenStock,
		AvailableStock: item.AvailableStock,
		IsEnabled:      item.IsEnabled,
		UpdatedAt:      item.UpdatedAt,
	}
}
