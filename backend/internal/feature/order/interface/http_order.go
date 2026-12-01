package interfaces

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"pinshaoshao/internal/feature/order/domain"

	"pinshaoshao/internal/feature/order/application"
	"pinshaoshao/internal/http/authctx"
	"pinshaoshao/internal/http/httpx"
	"strconv"

	"github.com/gin-gonic/gin"
)

type OrderService interface {
	Create(ctx context.Context, userID int, input application.CreateOrderInput) (*domain.Order, error)
	CreateDirect(ctx context.Context, userID int, input application.CreateDirectOrderInput) (*domain.Order, error)
	List(ctx context.Context, userID int, filter application.OrderListFilter) (*application.OrderListResult, error)
	ListMerchant(ctx context.Context, shopID int, filter application.MerchantOrderListFilter) (*application.MerchantOrderListResult, error)
	GetMerchant(ctx context.Context, shopID int, subOrderID int) (*application.MerchantOrderDetail, error)
	GetMerchantReceiver(ctx context.Context, shopID int, subOrderID int) (*application.MerchantOrderReceiver, error)
	Get(ctx context.Context, userID int, orderID int) (*domain.Order, error)
}

type OrderCanceller interface {
	Cancel(ctx context.Context, userID int, orderID int) error
}

type OrderController struct {
	orderService OrderService
	canceller    OrderCanceller
}

// NewOrderController builds the order HTTP controller.
func NewOrderController(orderService OrderService) *OrderController {
	return &OrderController{orderService: orderService}
}

func (c *OrderController) SetCanceller(canceller OrderCanceller) {
	c.canceller = canceller
}

// Create places an order from selected cart items.
//
// @Summary     Create an order
// @Description Place an order from selected cart items. The checkout key makes retries idempotent.
// @Tags        Orders
// @Accept      json
// @Produce     json
// @Param       request body CreateOrderRequest true "Checkout request"
// @Success     201 {object} OrderResponse
// @Failure     400 {object} httpx.ErrorResponse
// @Failure     401 {object} httpx.ErrorResponse
// @Failure     403 {object} httpx.ErrorResponse
// @Failure     409 {object} httpx.ErrorResponse
// @Failure     500 {object} httpx.ErrorResponse
// @Security    BearerAuth
// @Router      /orders [post]
func (c *OrderController) Create(ctx *gin.Context) {
	var req CreateOrderRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{Error: domain.ErrInvalidCheckout.Error()})
		return
	}

	items := make([]application.CreateOrderItem, 0, len(req.Items))
	for _, item := range req.Items {
		items = append(items, application.CreateOrderItem{
			CartItemID: item.CartItemID,
			Quantity:   item.Quantity,
		})
	}

	order, err := c.orderService.Create(ctx.Request.Context(), authctx.MustUserID(ctx), application.CreateOrderInput{
		CheckoutKey:     req.CheckoutKey,
		Items:           items,
		ReceiverName:    req.ReceiverName,
		ReceiverPhone:   req.ReceiverPhone,
		ShippingAddress: req.ShippingAddress,
	})
	if err != nil {
		c.writeError(ctx, "create order", err)
		return
	}
	ctx.JSON(http.StatusCreated, newOrderResponse(order))
}

// CreateDirect places an order for one SKU without changing the cart.
//
// @Summary     Create a direct-purchase order
// @Description Place an order directly from a product detail page. The checkout key makes retries idempotent.
// @Tags        Orders
// @Accept      json
// @Produce     json
// @Param       request body CreateDirectOrderRequest true "Direct purchase request"
// @Success     201 {object} OrderResponse
// @Failure     400 {object} httpx.ErrorResponse
// @Failure     401 {object} httpx.ErrorResponse
// @Failure     403 {object} httpx.ErrorResponse
// @Failure     409 {object} httpx.ErrorResponse
// @Failure     500 {object} httpx.ErrorResponse
// @Security    BearerAuth
// @Router      /orders/direct [post]
func (c *OrderController) CreateDirect(ctx *gin.Context) {
	var req CreateDirectOrderRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{Error: domain.ErrInvalidCheckout.Error()})
		return
	}

	order, err := c.orderService.CreateDirect(
		ctx.Request.Context(),
		authctx.MustUserID(ctx),
		application.CreateDirectOrderInput{
			CheckoutKey:     req.CheckoutKey,
			SKUID:           req.SKUID,
			Quantity:        req.Quantity,
			ReceiverName:    req.ReceiverName,
			ReceiverPhone:   req.ReceiverPhone,
			ShippingAddress: req.ShippingAddress,
		},
	)
	if err != nil {
		c.writeError(ctx, "create direct order", err)
		return
	}
	ctx.JSON(http.StatusCreated, newOrderResponse(order))
}

// List returns the authenticated buyer's orders.
//
// @Summary     List orders
// @Description List the authenticated buyer's orders newest first.
// @Tags        Orders
// @Produce     json
// @Param       page query int false "Page number" default(1)
// @Param       page_size query int false "Page size" default(10)
// @Success     200 {object} OrderListResponse
// @Failure     400 {object} httpx.ErrorResponse
// @Failure     401 {object} httpx.ErrorResponse
// @Failure     403 {object} httpx.ErrorResponse
// @Failure     500 {object} httpx.ErrorResponse
// @Security    BearerAuth
// @Router      /orders [get]
func (c *OrderController) List(ctx *gin.Context) {
	var req ListOrdersQuery
	if err := ctx.ShouldBindQuery(&req); err != nil {
		ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{Error: domain.ErrInvalidOrderList.Error()})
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

	result, err := c.orderService.List(
		ctx.Request.Context(),
		authctx.MustUserID(ctx),
		application.OrderListFilter{Page: page, PageSize: pageSize},
	)
	if err != nil {
		if errors.Is(err, domain.ErrInvalidOrderList) {
			ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{Error: domain.ErrInvalidOrderList.Error()})
			return
		}
		slog.ErrorContext(ctx.Request.Context(), "list orders", "error", err)
		ctx.JSON(http.StatusInternalServerError, httpx.ErrorResponse{Error: domain.ErrInternalServer.Error()})
		return
	}

	items := make([]OrderSummaryResponse, 0, len(result.Orders))
	for i := range result.Orders {
		items = append(items, newOrderSummaryResponse(&result.Orders[i]))
	}
	totalPages := 0
	if result.PageSize > 0 {
		totalPages = int((result.Total + int64(result.PageSize) - 1) / int64(result.PageSize))
	}
	ctx.JSON(http.StatusOK, OrderListResponse{
		Items:      items,
		Page:       result.Page,
		PageSize:   result.PageSize,
		Total:      result.Total,
		TotalPages: totalPages,
	})
}

// Get returns one order owned by the authenticated buyer.
//
// @Summary     Get an order
// @Description Get an order and its sub-orders with immutable item snapshots.
// @Tags        Orders
// @Produce     json
// @Param       orderID path int true "Order ID"
// @Success     200 {object} OrderResponse
// @Failure     401 {object} httpx.ErrorResponse
// @Failure     403 {object} httpx.ErrorResponse
// @Failure     404 {object} httpx.ErrorResponse
// @Failure     500 {object} httpx.ErrorResponse
// @Security    BearerAuth
// @Router      /orders/{orderID} [get]
func (c *OrderController) Get(ctx *gin.Context) {
	orderID, err := strconv.Atoi(ctx.Param("orderID"))
	if err != nil || orderID <= 0 {
		ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{Error: domain.ErrInvalidOrderID.Error()})
		return
	}

	order, err := c.orderService.Get(ctx.Request.Context(), authctx.MustUserID(ctx), orderID)
	if err != nil {
		c.writeError(ctx, "get order", err)
		return
	}
	ctx.JSON(http.StatusOK, newOrderResponse(order))
}

// Cancel cancels an unpaid order.
//
// @Summary     Cancel an order
// @Description Cancel a pending-payment order and release its frozen stock. Repeated cancellation succeeds.
// @Tags        Orders
// @Produce     json
// @Param       orderID path int true "Order ID"
// @Success     200 {object} OrderResponse
// @Failure     400 {object} httpx.ErrorResponse
// @Failure     401 {object} httpx.ErrorResponse
// @Failure     403 {object} httpx.ErrorResponse
// @Failure     404 {object} httpx.ErrorResponse
// @Failure     409 {object} httpx.ErrorResponse
// @Failure     500 {object} httpx.ErrorResponse
// @Security    BearerAuth
// @Router      /orders/{orderID}/cancel [post]
func (c *OrderController) Cancel(ctx *gin.Context) {
	orderID, err := strconv.Atoi(ctx.Param("orderID"))
	if err != nil || orderID <= 0 {
		ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{Error: domain.ErrInvalidOrderID.Error()})
		return
	}

	if err := c.canceller.Cancel(ctx.Request.Context(), authctx.MustUserID(ctx), orderID); err != nil {
		c.writeError(ctx, "cancel order", err)
		return
	}
	order, err := c.orderService.Get(ctx.Request.Context(), authctx.MustUserID(ctx), orderID)
	if err != nil {
		c.writeError(ctx, "get order", err)
		return
	}
	ctx.JSON(http.StatusOK, newOrderResponse(order))
}

func (c *OrderController) writeError(ctx *gin.Context, operation string, err error) {
	switch {
	case errors.Is(err, domain.ErrInvalidCheckout):
		ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{Error: domain.ErrInvalidCheckout.Error()})
	case errors.Is(err, domain.ErrInvalidOrderID):
		ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{Error: domain.ErrInvalidOrderID.Error()})
	case errors.Is(err, domain.ErrCheckoutConflict):
		ctx.JSON(http.StatusConflict, httpx.ErrorResponse{Error: domain.ErrCheckoutConflict.Error()})
	case errors.Is(err, domain.ErrCartItemsChanged):
		ctx.JSON(http.StatusConflict, httpx.ErrorResponse{Error: domain.ErrCartItemsChanged.Error()})
	case errors.Is(err, domain.ErrProductUnavailable):
		ctx.JSON(http.StatusConflict, httpx.ErrorResponse{Error: domain.ErrProductUnavailable.Error()})
	case errors.Is(err, domain.ErrInsufficientStock):
		ctx.JSON(http.StatusConflict, httpx.ErrorResponse{Error: domain.ErrInsufficientStock.Error()})
	case errors.Is(err, domain.ErrOrderNotFound):
		ctx.JSON(http.StatusNotFound, httpx.ErrorResponse{Error: domain.ErrOrderNotFound.Error()})
	case errors.Is(err, domain.ErrOrderCannotCancel):
		ctx.JSON(http.StatusConflict, httpx.ErrorResponse{Error: domain.ErrOrderCannotCancel.Error()})
	case errors.Is(err, domain.ErrReceiverUnavailable):
		ctx.JSON(http.StatusConflict, httpx.ErrorResponse{Error: domain.ErrReceiverUnavailable.Error()})
	case errors.Is(err, domain.ErrOrderAmountInvalid):
		ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{Error: domain.ErrOrderAmountInvalid.Error()})
	case errors.Is(err, domain.ErrPaymentProviderUnavailable):
		slog.ErrorContext(ctx.Request.Context(), operation, "error", err)
		ctx.JSON(http.StatusBadGateway, httpx.ErrorResponse{Error: domain.ErrPaymentProviderUnavailable.Error()})
	default:
		slog.ErrorContext(ctx.Request.Context(), operation, "error", err)
		ctx.JSON(http.StatusInternalServerError, httpx.ErrorResponse{Error: domain.ErrInternalServer.Error()})
	}
}

func newOrderResponse(order *domain.Order) OrderResponse {
	subOrders := make([]SubOrderResponse, 0, len(order.SubOrders))
	for i := range order.SubOrders {
		subOrder := &order.SubOrders[i]
		items := make([]OrderItemResponse, 0, len(subOrder.Items))
		for j := range subOrder.Items {
			item := &subOrder.Items[j]
			items = append(items, OrderItemResponse{
				ID:              item.ID,
				ProductID:       item.ProductID,
				SKUID:           item.SKUID,
				ProductName:     item.ProductName,
				SKUSpecs:        item.Specs,
				UnitPriceCents:  item.UnitPriceCents,
				Quantity:        item.Quantity,
				LineAmountCents: item.LineAmountCents,
			})
		}
		subOrders = append(subOrders, SubOrderResponse{
			ID:               subOrder.ID,
			ShopID:           subOrder.ShopID,
			ShopName:         subOrder.ShopName,
			Status:           string(subOrder.Status),
			TotalAmountCents: subOrder.TotalAmountCents,
			Items:            items,
		})
	}

	return OrderResponse{
		ID:               order.ID,
		Status:           string(order.Status),
		TotalAmountCents: order.TotalAmountCents,
		ReceiverName:     order.ReceiverName,
		ReceiverPhone:    order.ReceiverPhone,
		ShippingAddress:  order.ShippingAddress,
		ExpiresAt:        order.ExpiresAt(),
		PaidAt:           order.PaidAt,
		CreatedAt:        order.CreatedAt,
		UpdatedAt:        order.UpdatedAt,
		SubOrders:        subOrders,
	}
}

func newOrderSummaryResponse(order *application.OrderSummary) OrderSummaryResponse {
	return OrderSummaryResponse{
		ID:               order.ID,
		Status:           string(order.Status),
		TotalAmountCents: order.TotalAmountCents,
		ItemCount:        order.ItemCount,
		ShopCount:        order.ShopCount,
		ExpiresAt:        order.ExpiresAt(),
		CreatedAt:        order.CreatedAt,
	}
}
