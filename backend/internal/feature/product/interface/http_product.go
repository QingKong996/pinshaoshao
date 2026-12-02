package interfaces

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"pinshaoshao/internal/feature/product/domain"

	"pinshaoshao/internal/feature/product/application"
	"pinshaoshao/internal/http/authctx"
	"pinshaoshao/internal/http/httpx"

	"github.com/gin-gonic/gin"
)

// ProductService is the product service surface the controller depends on.
type ProductService interface {
	List(ctx context.Context, shopID int, filter application.ProductListFilter) (*application.ProductListResult, error)
	Get(ctx context.Context, shopID int, productID int) (*application.ProductSummary, error)
	Create(ctx context.Context, shopID int, input application.CreateProductInput) (*application.ProductSummary, error)
	Update(ctx context.Context, shopID int, productID int, input application.UpdateProductInput) (*application.ProductSummary, error)
	UpdateStatus(ctx context.Context, shopID int, productID int, status domain.ProductStatus) (*application.ProductSummary, error)
	Delete(ctx context.Context, shopID int, productID int) error
}

type ProductController struct {
	productService ProductService
}

func NewProductController(productService ProductService) *ProductController {
	return &ProductController{productService: productService}
}

// List returns a filtered and sorted page of products of the authenticated shop.
//
// @Summary     List merchant products
// @Description List a filtered and sorted page of the authenticated shop's products with their SKU aggregates.
// @Tags        Merchant Products
// @Produce     json
// @Param       page query int false "Page number" default(1)
// @Param       page_size query int false "Page size" default(10)
// @Param       sort query string false "Sort field" Enums(created_at,updated_at,name,category,status,sku_count,min_price) default(created_at)
// @Param       order query string false "Sort direction" Enums(asc,desc) default(desc)
// @Param       search query string false "Search product name or description"
// @Param       status query string false "Product status" Enums(on_shelf,off_shelf)
// @Param       category_id query int false "Category ID"
// @Param       uncategorized query bool false "Only uncategorized products"
// @Success     200 {object} ProductListResponse
// @Failure     400 {object} httpx.ErrorResponse
// @Failure     401 {object} httpx.ErrorResponse
// @Failure     403 {object} httpx.ErrorResponse
// @Failure     500 {object} httpx.ErrorResponse
// @Security    BearerAuth
// @Router      /merchant/products [get]
func (c *ProductController) List(ctx *gin.Context) {
	var req ListProductsQuery
	if err := ctx.ShouldBindQuery(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{
			Error: domain.ErrInvalidProductListQuery.Error(),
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

	result, err := c.productService.List(
		ctx.Request.Context(),
		authctx.MustShopID(ctx),
		application.ProductListFilter{
			Search:        req.Search,
			Status:        domain.ProductStatus(req.Status),
			CategoryID:    req.CategoryID,
			Uncategorized: req.Uncategorized,
			Sort:          application.ProductSort(req.Sort),
			Order:         application.ProductSortOrder(req.Order),
			Page:          page,
			PageSize:      pageSize,
		},
	)
	if err != nil {
		if errors.Is(err, domain.ErrInvalidProductListQuery) {
			ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{
				Error: domain.ErrInvalidProductListQuery.Error(),
			})
			return
		}
		slog.ErrorContext(ctx.Request.Context(), "list products", "error", err)
		ctx.JSON(http.StatusInternalServerError, httpx.ErrorResponse{
			Error: domain.ErrInternalServer.Error(),
		})
		return
	}

	items := make([]ProductResponse, 0, len(result.Products))
	for i := range result.Products {
		items = append(items, newProductResponse(&result.Products[i]))
	}
	totalPages := 0
	if result.PageSize > 0 {
		totalPages = int((result.Total + int64(result.PageSize) - 1) / int64(result.PageSize))
	}
	ctx.JSON(http.StatusOK, ProductListResponse{
		Items:      items,
		Page:       result.Page,
		PageSize:   result.PageSize,
		Total:      result.Total,
		TotalPages: totalPages,
	})
}

// Get returns a product of the authenticated shop.
//
// @Summary     Get a merchant product
// @Description Return a product of the authenticated shop with its SKU aggregates.
// @Tags        Merchant Products
// @Produce     json
// @Param       productID path int true "Product ID"
// @Success     200 {object} ProductResponse
// @Failure     400 {object} httpx.ErrorResponse
// @Failure     401 {object} httpx.ErrorResponse
// @Failure     403 {object} httpx.ErrorResponse
// @Failure     404 {object} httpx.ErrorResponse
// @Failure     500 {object} httpx.ErrorResponse
// @Security    BearerAuth
// @Router      /merchant/products/{productID} [get]
func (c *ProductController) Get(ctx *gin.Context) {
	productID, ok := pathID(ctx, "productID")
	if !ok {
		ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{
			Error: domain.ErrInvalidProductID.Error(),
		})
		return
	}

	product, err := c.productService.Get(ctx.Request.Context(), authctx.MustShopID(ctx), productID)
	if err != nil {
		if errors.Is(err, domain.ErrProductNotFound) {
			ctx.JSON(http.StatusNotFound, httpx.ErrorResponse{
				Error: domain.ErrProductNotFound.Error(),
			})
			return
		}
		slog.ErrorContext(ctx.Request.Context(), "get product", "product_id", productID, "error", err)
		ctx.JSON(http.StatusInternalServerError, httpx.ErrorResponse{
			Error: domain.ErrInternalServer.Error(),
		})
		return
	}

	ctx.JSON(http.StatusOK, newProductResponse(product))
}

// Create adds a product to the authenticated shop.
//
// @Summary     Create a merchant product
// @Description Add a product to the authenticated shop.
// @Tags        Merchant Products
// @Accept      json
// @Produce     json
// @Param       request body CreateProductRequest true "Product details"
// @Success     201 {object} ProductResponse
// @Failure     400 {object} httpx.ErrorResponse "Invalid payload or a category of another shop"
// @Failure     401 {object} httpx.ErrorResponse
// @Failure     403 {object} httpx.ErrorResponse
// @Failure     500 {object} httpx.ErrorResponse
// @Security    BearerAuth
// @Router      /merchant/products [post]
func (c *ProductController) Create(ctx *gin.Context) {
	var req CreateProductRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{
			Error: domain.ErrInvalidJsonFormat.Error(),
		})
		return
	}

	product, err := c.productService.Create(
		ctx.Request.Context(),
		authctx.MustShopID(ctx),
		application.CreateProductInput{
			Name:        req.Name,
			Description: req.Description,
			CategoryID:  req.CategoryID,
			Status:      domain.ProductStatus(req.Status),
		},
	)
	if err != nil {
		if errors.Is(err, domain.ErrInvalidCategoryID) {
			ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{
				Error: domain.ErrInvalidCategoryID.Error(),
			})
			return
		}
		if errors.Is(err, domain.ErrInvalidProductDescription) || errors.Is(err, domain.ErrInvalidProductName) || errors.Is(err, domain.ErrInvalidProductStatus) {
			ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{
				Error: productValidationError(err),
			})
			return
		}
		slog.ErrorContext(ctx.Request.Context(), "create product", "error", err)
		ctx.JSON(http.StatusInternalServerError, httpx.ErrorResponse{
			Error: domain.ErrInternalServer.Error(),
		})
		return
	}

	ctx.JSON(http.StatusCreated, newProductResponse(product))
}

// Update replaces the editable fields of a product of the authenticated shop.
//
// @Summary     Update a merchant product
// @Description Update the name, description, category and status of a product of the authenticated shop.
// @Tags        Merchant Products
// @Accept      json
// @Produce     json
// @Param       productID path int true "Product ID"
// @Param       request body UpdateProductRequest true "Product details"
// @Success     200 {object} ProductResponse
// @Failure     400 {object} httpx.ErrorResponse "Invalid payload or a category of another shop"
// @Failure     401 {object} httpx.ErrorResponse
// @Failure     403 {object} httpx.ErrorResponse
// @Failure     404 {object} httpx.ErrorResponse
// @Failure     500 {object} httpx.ErrorResponse
// @Security    BearerAuth
// @Router      /merchant/products/{productID} [patch]
func (c *ProductController) Update(ctx *gin.Context) {
	productID, ok := pathID(ctx, "productID")
	if !ok {
		ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{
			Error: domain.ErrInvalidProductID.Error(),
		})
		return
	}

	var req UpdateProductRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{
			Error: domain.ErrInvalidJsonFormat.Error(),
		})
		return
	}

	product, err := c.productService.Update(
		ctx.Request.Context(),
		authctx.MustShopID(ctx),
		productID,
		application.UpdateProductInput{
			Name:        req.Name,
			Description: req.Description,
			CategoryID:  req.CategoryID,
			Status:      domain.ProductStatus(req.Status),
		},
	)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrProductNotFound):
			ctx.JSON(http.StatusNotFound, httpx.ErrorResponse{
				Error: domain.ErrProductNotFound.Error(),
			})
		case errors.Is(err, domain.ErrInvalidCategoryID):
			ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{
				Error: domain.ErrInvalidCategoryID.Error(),
			})
		case errors.Is(err, domain.ErrInvalidProductDescription), errors.Is(err, domain.ErrInvalidProductName), errors.Is(err, domain.ErrInvalidProductStatus):
			ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{
				Error: productValidationError(err),
			})
		default:
			slog.ErrorContext(ctx.Request.Context(), "update product", "product_id", productID, "error", err)
			ctx.JSON(http.StatusInternalServerError, httpx.ErrorResponse{
				Error: domain.ErrInternalServer.Error(),
			})
		}
		return
	}

	ctx.JSON(http.StatusOK, newProductResponse(product))
}

func (controller *ProductController) UpdateStatus(ctx *gin.Context) {
	productID, ok := pathID(ctx, "productID")
	if !ok {
		ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{Error: domain.ErrInvalidProductID.Error()})
		return
	}
	var request UpdateProductStatusRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{Error: domain.ErrInvalidJsonFormat.Error()})
		return
	}
	product, err := controller.productService.UpdateStatus(ctx.Request.Context(), authctx.MustShopID(ctx), productID, domain.ProductStatus(request.Status))
	switch {
	case err == nil:
		ctx.JSON(http.StatusOK, newProductResponse(product))
	case errors.Is(err, domain.ErrProductNotFound):
		ctx.JSON(http.StatusNotFound, httpx.ErrorResponse{Error: domain.ErrProductNotFound.Error()})
	case errors.Is(err, domain.ErrInvalidProductStatus):
		ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{Error: domain.ErrInvalidProductStatus.Error()})
	default:
		slog.ErrorContext(ctx.Request.Context(), "update product status", "product_id", productID, "error", err)
		ctx.JSON(http.StatusInternalServerError, httpx.ErrorResponse{Error: domain.ErrInternalServer.Error()})
	}
}

func productValidationError(err error) string {
	if errors.Is(err, domain.ErrInvalidProductName) {
		return domain.ErrInvalidProductName.Error()
	}
	if errors.Is(err, domain.ErrInvalidProductStatus) {
		return domain.ErrInvalidProductStatus.Error()
	}
	return domain.ErrInvalidProductDescription.Error()
}

// Delete removes a product of the authenticated shop.
//
// @Summary     Delete a merchant product
// @Description Delete a product of the authenticated shop when all of its inventory is empty; its SKUs are removed with it.
// @Tags        Merchant Products
// @Param       productID path int true "Product ID"
// @Success     204
// @Failure     400 {object} httpx.ErrorResponse
// @Failure     401 {object} httpx.ErrorResponse
// @Failure     403 {object} httpx.ErrorResponse
// @Failure     404 {object} httpx.ErrorResponse
// @Failure     409 {object} httpx.ErrorResponse "Product inventory is not empty"
// @Failure     500 {object} httpx.ErrorResponse
// @Security    BearerAuth
// @Router      /merchant/products/{productID} [delete]
func (c *ProductController) Delete(ctx *gin.Context) {
	productID, ok := pathID(ctx, "productID")
	if !ok {
		ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{
			Error: domain.ErrInvalidProductID.Error(),
		})
		return
	}

	err := c.productService.Delete(ctx.Request.Context(), authctx.MustShopID(ctx), productID)
	if err != nil {
		switch {
		case errors.Is(err, domain.ErrProductNotFound):
			ctx.JSON(http.StatusNotFound, httpx.ErrorResponse{
				Error: domain.ErrProductNotFound.Error(),
			})
		case errors.Is(err, domain.ErrProductHasInventory):
			ctx.JSON(http.StatusConflict, httpx.ErrorResponse{
				Error: domain.ErrProductHasInventory.Error(),
			})
		default:
			slog.ErrorContext(ctx.Request.Context(), "delete product", "product_id", productID, "error", err)
			ctx.JSON(http.StatusInternalServerError, httpx.ErrorResponse{
				Error: domain.ErrInternalServer.Error(),
			})
		}
		return
	}

	ctx.Status(http.StatusNoContent)
}

func newProductResponse(product *application.ProductSummary) ProductResponse {
	return ProductResponse{
		ID:            product.ID,
		Name:          product.Name,
		Description:   product.Description,
		Status:        string(product.Status),
		CategoryID:    product.CategoryID,
		CategoryName:  product.CategoryName,
		SKUCount:      product.SKUCount,
		MinPriceCents: product.MinPriceCents,
		MaxPriceCents: product.MaxPriceCents,
		CreatedAt:     product.CreatedAt,
		UpdatedAt:     product.UpdatedAt,
	}
}
