package interfaces

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"pinshaoshao/internal/feature/product/domain"

	"pinshaoshao/internal/http/authctx"
	"pinshaoshao/internal/http/httpx"

	"github.com/gin-gonic/gin"
)

// ProductCategoryService is the category service surface the controller depends on.
type ProductCategoryService interface {
	List(ctx context.Context, shopID int) ([]domain.ProductCategory, error)
	Create(ctx context.Context, shopID int, name string) (*domain.ProductCategory, error)
	Update(ctx context.Context, shopID int, categoryID int, name string) (*domain.ProductCategory, error)
	Delete(ctx context.Context, shopID int, categoryID int) error
}

type ProductCategoryController struct {
	categoryService ProductCategoryService
}

func NewProductCategoryController(categoryService ProductCategoryService) *ProductCategoryController {
	return &ProductCategoryController{categoryService: categoryService}
}

// List returns the categories of the authenticated shop.
//
// @Summary     List merchant categories
// @Description List the categories of the authenticated shop with their product counts.
// @Tags        Merchant Categories
// @Produce     json
// @Success     200 {array} ProductCategoryResponse
// @Failure     401 {object} httpx.ErrorResponse
// @Failure     403 {object} httpx.ErrorResponse
// @Failure     500 {object} httpx.ErrorResponse
// @Security    BearerAuth
// @Router      /merchant/categories [get]
func (c *ProductCategoryController) List(ctx *gin.Context) {
	categories, err := c.categoryService.List(ctx.Request.Context(), authctx.MustShopID(ctx))
	if err != nil {
		slog.ErrorContext(ctx.Request.Context(), "list product categories", "error", err)
		ctx.JSON(http.StatusInternalServerError, httpx.ErrorResponse{
			Error: domain.ErrInternalServer.Error(),
		})
		return
	}

	response := make([]ProductCategoryResponse, 0, len(categories))
	for i := range categories {
		response = append(response, newProductCategoryResponse(&categories[i]))
	}
	ctx.JSON(http.StatusOK, response)
}

// Create adds a category to the authenticated shop.
//
// @Summary     Create a product category
// @Description Add a category to the authenticated shop.
// @Tags        Merchant Categories
// @Accept      json
// @Produce     json
// @Param       request body CreateProductCategoryRequest true "Category details"
// @Success     201 {object} ProductCategoryResponse
// @Failure     400 {object} httpx.ErrorResponse
// @Failure     401 {object} httpx.ErrorResponse
// @Failure     403 {object} httpx.ErrorResponse
// @Failure     409 {object} httpx.ErrorResponse "Category name already exists"
// @Failure     500 {object} httpx.ErrorResponse
// @Security    BearerAuth
// @Router      /merchant/categories [post]
func (c *ProductCategoryController) Create(ctx *gin.Context) {
	var req CreateProductCategoryRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{
			Error: domain.ErrInvalidJsonFormat.Error(),
		})
		return
	}

	category, err := c.categoryService.Create(ctx.Request.Context(), authctx.MustShopID(ctx), req.Name)
	if err != nil {
		if errors.Is(err, domain.ErrInvalidCategoryName) {
			ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{Error: domain.ErrInvalidCategoryName.Error()})
			return
		}
		if errors.Is(err, domain.ErrCategoryNameTaken) {
			ctx.JSON(http.StatusConflict, httpx.ErrorResponse{
				Error: domain.ErrCategoryNameTaken.Error(),
			})
			return
		}
		slog.ErrorContext(ctx.Request.Context(), "create product category", "error", err)
		ctx.JSON(http.StatusInternalServerError, httpx.ErrorResponse{
			Error: domain.ErrInternalServer.Error(),
		})
		return
	}

	ctx.JSON(http.StatusCreated, newProductCategoryResponse(category))
}

// Update renames a category of the authenticated shop.
//
// @Summary     Update a product category
// @Description Rename a category of the authenticated shop.
// @Tags        Merchant Categories
// @Accept      json
// @Produce     json
// @Param       categoryID path int true "Category ID"
// @Param       request body UpdateProductCategoryRequest true "Category details"
// @Success     200 {object} ProductCategoryResponse
// @Failure     400 {object} httpx.ErrorResponse
// @Failure     401 {object} httpx.ErrorResponse
// @Failure     403 {object} httpx.ErrorResponse
// @Failure     404 {object} httpx.ErrorResponse
// @Failure     409 {object} httpx.ErrorResponse "Category name already exists"
// @Failure     500 {object} httpx.ErrorResponse
// @Security    BearerAuth
// @Router      /merchant/categories/{categoryID} [patch]
func (c *ProductCategoryController) Update(ctx *gin.Context) {
	categoryID, ok := pathID(ctx, "categoryID")
	if !ok {
		ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{
			Error: domain.ErrInvalidCategoryID.Error(),
		})
		return
	}

	var req UpdateProductCategoryRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{
			Error: domain.ErrInvalidJsonFormat.Error(),
		})
		return
	}

	category, err := c.categoryService.Update(ctx.Request.Context(), authctx.MustShopID(ctx), categoryID, req.Name)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrCategoryNotFound):
			ctx.JSON(http.StatusNotFound, httpx.ErrorResponse{
				Error: domain.ErrCategoryNotFound.Error(),
			})
		case errors.Is(err, domain.ErrCategoryNameTaken):
			ctx.JSON(http.StatusConflict, httpx.ErrorResponse{
				Error: domain.ErrCategoryNameTaken.Error(),
			})
		case errors.Is(err, domain.ErrInvalidCategoryName):
			ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{Error: domain.ErrInvalidCategoryName.Error()})
		default:
			slog.ErrorContext(ctx.Request.Context(), "update product category", "category_id", categoryID, "error", err)
			ctx.JSON(http.StatusInternalServerError, httpx.ErrorResponse{
				Error: domain.ErrInternalServer.Error(),
			})
		}
		return
	}

	ctx.JSON(http.StatusOK, newProductCategoryResponse(category))
}

// Delete removes a category of the authenticated shop.
//
// @Summary     Delete a product category
// @Description Delete a category of the authenticated shop; its products become uncategorized.
// @Tags        Merchant Categories
// @Param       categoryID path int true "Category ID"
// @Success     204
// @Failure     400 {object} httpx.ErrorResponse
// @Failure     401 {object} httpx.ErrorResponse
// @Failure     403 {object} httpx.ErrorResponse
// @Failure     404 {object} httpx.ErrorResponse
// @Failure     500 {object} httpx.ErrorResponse
// @Security    BearerAuth
// @Router      /merchant/categories/{categoryID} [delete]
func (c *ProductCategoryController) Delete(ctx *gin.Context) {
	categoryID, ok := pathID(ctx, "categoryID")
	if !ok {
		ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{
			Error: domain.ErrInvalidCategoryID.Error(),
		})
		return
	}

	err := c.categoryService.Delete(ctx.Request.Context(), authctx.MustShopID(ctx), categoryID)
	if err != nil {
		if errors.Is(err, domain.ErrCategoryNotFound) {
			ctx.JSON(http.StatusNotFound, httpx.ErrorResponse{
				Error: domain.ErrCategoryNotFound.Error(),
			})
			return
		}
		slog.ErrorContext(ctx.Request.Context(), "delete product category", "category_id", categoryID, "error", err)
		ctx.JSON(http.StatusInternalServerError, httpx.ErrorResponse{
			Error: domain.ErrInternalServer.Error(),
		})
		return
	}

	ctx.Status(http.StatusNoContent)
}

func newProductCategoryResponse(category *domain.ProductCategory) ProductCategoryResponse {
	return ProductCategoryResponse{
		ID:           category.ID,
		Name:         category.Name,
		ProductCount: category.ProductCount,
		CreatedAt:    category.CreatedAt,
		UpdatedAt:    category.UpdatedAt,
	}
}
