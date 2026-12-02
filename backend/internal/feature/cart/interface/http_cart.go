package interfaces

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"pinshaoshao/internal/feature/cart/domain"

	"pinshaoshao/internal/http/authctx"
	"pinshaoshao/internal/http/httpx"

	"pinshaoshao/internal/money"

	"github.com/gin-gonic/gin"
)

type CartService interface {
	List(ctx context.Context, userID int) ([]domain.CartItem, error)
	Add(ctx context.Context, userID int, skuID int, quantity int) (*domain.CartItem, error)
	UpdateQuantity(ctx context.Context, userID int, itemID int, quantity int) (*domain.CartItem, error)
	Delete(ctx context.Context, userID int, itemID int) error
}

type CartController struct {
	cartService CartService
}

func NewCartController(cartService CartService) *CartController {
	return &CartController{cartService: cartService}
}

// List returns the authenticated buyer's cart.
//
// @Summary     List cart items
// @Description List the authenticated buyer's cart with snapshot data and current availability.
// @Tags        Cart
// @Produce     json
// @Success     200 {array} CartItemResponse
// @Failure     401 {object} httpx.ErrorResponse
// @Failure     403 {object} httpx.ErrorResponse
// @Failure     500 {object} httpx.ErrorResponse
// @Security    BearerAuth
// @Router      /cart [get]
func (c *CartController) List(ctx *gin.Context) {
	items, err := c.cartService.List(ctx.Request.Context(), authctx.MustUserID(ctx))
	if err != nil {
		slog.ErrorContext(ctx.Request.Context(), "list cart", "error", err)
		ctx.JSON(http.StatusInternalServerError, httpx.ErrorResponse{Error: domain.ErrInternalServer.Error()})
		return
	}

	response := make([]CartItemResponse, 0, len(items))
	for i := range items {
		response = append(response, newCartItemResponse(&items[i]))
	}
	ctx.JSON(http.StatusOK, response)
}

// Add puts a SKU into the authenticated buyer's cart.
//
// @Summary     Add a cart item
// @Description Add an on-shelf, enabled SKU with available stock. Repeated adds accumulate quantity.
// @Tags        Cart
// @Accept      json
// @Produce     json
// @Param       request body AddCartItemRequest true "SKU and quantity"
// @Success     201 {object} CartItemResponse
// @Failure     400 {object} httpx.ErrorResponse
// @Failure     401 {object} httpx.ErrorResponse
// @Failure     403 {object} httpx.ErrorResponse
// @Failure     404 {object} httpx.ErrorResponse
// @Failure     409 {object} httpx.ErrorResponse
// @Failure     500 {object} httpx.ErrorResponse
// @Security    BearerAuth
// @Router      /cart/items [post]
func (c *CartController) Add(ctx *gin.Context) {
	var req AddCartItemRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{Error: domain.ErrInvalidCartItem.Error()})
		return
	}

	item, err := c.cartService.Add(
		ctx.Request.Context(),
		authctx.MustUserID(ctx),
		req.SKUID,
		req.Quantity,
	)
	if err != nil {
		c.writeError(ctx, "add cart item", err)
		return
	}
	ctx.JSON(http.StatusCreated, newCartItemResponse(item))
}

// UpdateQuantity sets the quantity of a cart item.
//
// @Summary     Update a cart item quantity
// @Description Set an absolute quantity for a cart item owned by the authenticated buyer.
// @Tags        Cart
// @Accept      json
// @Produce     json
// @Param       itemID path int true "Cart item ID"
// @Param       request body UpdateCartItemRequest true "Quantity"
// @Success     200 {object} CartItemResponse
// @Failure     400 {object} httpx.ErrorResponse
// @Failure     401 {object} httpx.ErrorResponse
// @Failure     403 {object} httpx.ErrorResponse
// @Failure     404 {object} httpx.ErrorResponse
// @Failure     500 {object} httpx.ErrorResponse
// @Security    BearerAuth
// @Router      /cart/items/{itemID} [patch]
func (c *CartController) UpdateQuantity(ctx *gin.Context) {
	itemID, ok := httpx.PathID(ctx, "itemID")
	if !ok {
		ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{Error: domain.ErrInvalidCartItemID.Error()})
		return
	}

	var req UpdateCartItemRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{Error: domain.ErrInvalidCartQuantity.Error()})
		return
	}

	item, err := c.cartService.UpdateQuantity(
		ctx.Request.Context(),
		authctx.MustUserID(ctx),
		itemID,
		req.Quantity,
	)
	if err != nil {
		c.writeError(ctx, "update cart item", err)
		return
	}
	ctx.JSON(http.StatusOK, newCartItemResponse(item))
}

// Delete removes a cart item.
//
// @Summary     Delete a cart item
// @Description Remove a cart item owned by the authenticated buyer.
// @Tags        Cart
// @Param       itemID path int true "Cart item ID"
// @Success     204
// @Failure     400 {object} httpx.ErrorResponse
// @Failure     401 {object} httpx.ErrorResponse
// @Failure     403 {object} httpx.ErrorResponse
// @Failure     404 {object} httpx.ErrorResponse
// @Failure     500 {object} httpx.ErrorResponse
// @Security    BearerAuth
// @Router      /cart/items/{itemID} [delete]
func (c *CartController) Delete(ctx *gin.Context) {
	itemID, ok := httpx.PathID(ctx, "itemID")
	if !ok {
		ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{Error: domain.ErrInvalidCartItemID.Error()})
		return
	}

	if err := c.cartService.Delete(ctx.Request.Context(), authctx.MustUserID(ctx), itemID); err != nil {
		c.writeError(ctx, "delete cart item", err)
		return
	}
	ctx.Status(http.StatusNoContent)
}

func (c *CartController) writeError(ctx *gin.Context, operation string, err error) {
	switch {
	case errors.Is(err, domain.ErrInvalidSKUID):
		ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{Error: domain.ErrInvalidSKUID.Error()})
	case errors.Is(err, domain.ErrInvalidCartItemID):
		ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{Error: domain.ErrInvalidCartItemID.Error()})
	case errors.Is(err, domain.ErrInvalidCartQuantity):
		ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{Error: domain.ErrInvalidCartQuantity.Error()})
	case errors.Is(err, domain.ErrInvalidCartItem):
		ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{Error: domain.ErrInvalidCartItem.Error()})
	case errors.Is(err, domain.ErrProductNotFound):
		ctx.JSON(http.StatusNotFound, httpx.ErrorResponse{Error: domain.ErrProductNotFound.Error()})
	case errors.Is(err, domain.ErrCartItemNotFound):
		ctx.JSON(http.StatusNotFound, httpx.ErrorResponse{Error: domain.ErrCartItemNotFound.Error()})
	case errors.Is(err, domain.ErrProductUnavailable):
		ctx.JSON(http.StatusConflict, httpx.ErrorResponse{Error: domain.ErrProductUnavailable.Error()})
	default:
		slog.ErrorContext(ctx.Request.Context(), operation, "error", err)
		ctx.JSON(http.StatusInternalServerError, httpx.ErrorResponse{Error: domain.ErrInternalServer.Error()})
	}
}

func newCartItemResponse(item *domain.CartItem) CartItemResponse {
	return CartItemResponse{
		ID:             item.ID,
		ProductID:      item.ProductID,
		SKUID:          item.SKUID,
		ProductName:    item.ProductName,
		SKUSpecs:       item.Specs,
		UnitPriceCents: money.FromInt64(item.UnitPriceCents),
		Quantity:       item.Quantity,
		LineTotalCents: money.Cents(item.LineTotalCents()),
		Availability:   string(item.Availability()),
		CreatedAt:      item.CreatedAt,
		UpdatedAt:      item.UpdatedAt,
	}
}
