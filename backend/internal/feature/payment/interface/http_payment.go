package interfaces

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strconv"

	"pinshaoshao/internal/feature/payment/domain"

	"pinshaoshao/internal/feature/payment/application"
	"pinshaoshao/internal/http/authctx"
	"pinshaoshao/internal/http/httpx"

	"github.com/gin-gonic/gin"
)

type PaymentService interface {
	Create(ctx context.Context, userID int, orderID int) (*domain.Payment, bool, error)
	Get(ctx context.Context, userID int, paymentNo string) (*domain.Payment, error)
	GetForOrder(ctx context.Context, userID int, orderID int) (*domain.Payment, error)
	Pay(ctx context.Context, userID int, paymentNo string) (*application.PaymentSession, error)
	Close(ctx context.Context, userID int, paymentNo string) (*domain.Payment, error)
}

type PaymentController struct {
	paymentService PaymentService
}

func NewPaymentController(paymentService PaymentService) *PaymentController {
	return &PaymentController{paymentService: paymentService}
}

// Create creates the single business payment for an order.
//
// @Summary     Create a payment
// @Description Create or return the single pending payment for an owned order. Repeated calls are idempotent.
// @Tags        Payments
// @Accept      json
// @Produce     json
// @Param       request body CreateOrderPaymentRequest true "Payment request"
// @Success     201 {object} OrderPaymentResponse
// @Success     200 {object} OrderPaymentResponse
// @Failure     400 {object} httpx.ErrorResponse
// @Failure     401 {object} httpx.ErrorResponse
// @Failure     404 {object} httpx.ErrorResponse
// @Failure     409 {object} httpx.ErrorResponse
// @Failure     500 {object} httpx.ErrorResponse
// @Security    BearerAuth
// @Router      /payments [post]
func (c *PaymentController) Create(ctx *gin.Context) {
	var request CreateOrderPaymentRequest
	if err := ctx.ShouldBindJSON(&request); err != nil {
		ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{Error: domain.ErrInvalidOrderID.Error()})
		return
	}

	payment, created, err := c.paymentService.Create(
		ctx.Request.Context(),
		authctx.MustUserID(ctx),
		request.OrderID,
	)
	if err != nil {
		writePaymentError(ctx, "create payment", err)
		return
	}

	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	ctx.JSON(status, newOrderPaymentResponse(payment, ""))
}

// Get returns an owned payment.
//
// @Summary     Get a payment
// @Description Get the status of an owned payment.
// @Tags        Payments
// @Produce     json
// @Param       paymentNo path string true "Payment number"
// @Success     200 {object} OrderPaymentResponse
// @Failure     400 {object} httpx.ErrorResponse
// @Failure     401 {object} httpx.ErrorResponse
// @Failure     404 {object} httpx.ErrorResponse
// @Failure     500 {object} httpx.ErrorResponse
// @Security    BearerAuth
// @Router      /payments/{paymentNo} [get]
func (c *PaymentController) Get(ctx *gin.Context) {
	payment, err := c.paymentService.Get(
		ctx.Request.Context(),
		authctx.MustUserID(ctx),
		ctx.Param("paymentNo"),
	)
	if err != nil {
		writePaymentError(ctx, "get payment", err)
		return
	}
	ctx.JSON(http.StatusOK, newOrderPaymentResponse(payment, ""))
}

// GetForOrder returns the payment and refund state for an owned order.
//
// @Summary     Get an order payment
// @Description Get the payment and refund state for an owned order.
// @Tags        Payments
// @Produce     json
// @Param       orderID path int true "Order ID"
// @Success     200 {object} OrderPaymentResponse
// @Failure     400 {object} httpx.ErrorResponse
// @Failure     401 {object} httpx.ErrorResponse
// @Failure     404 {object} httpx.ErrorResponse
// @Failure     500 {object} httpx.ErrorResponse
// @Security    BearerAuth
// @Router      /orders/{orderID}/payment [get]
func (c *PaymentController) GetForOrder(ctx *gin.Context) {
	orderID, err := strconv.Atoi(ctx.Param("orderID"))
	if err != nil || orderID <= 0 {
		ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{Error: domain.ErrInvalidOrderID.Error()})
		return
	}

	payment, err := c.paymentService.GetForOrder(
		ctx.Request.Context(),
		authctx.MustUserID(ctx),
		orderID,
	)
	if err != nil {
		writePaymentError(ctx, "get order payment", err)
		return
	}
	ctx.JSON(http.StatusOK, newOrderPaymentResponse(payment, ""))
}

// Pay creates or reuses the provider checkout session.
//
// @Summary     Pay a payment
// @Description Open or reuse the provider checkout session for an owned pending payment.
// @Tags        Payments
// @Produce     json
// @Param       paymentNo path string true "Payment number"
// @Success     200 {object} OrderPaymentResponse
// @Failure     400 {object} httpx.ErrorResponse
// @Failure     401 {object} httpx.ErrorResponse
// @Failure     404 {object} httpx.ErrorResponse
// @Failure     409 {object} httpx.ErrorResponse
// @Failure     502 {object} httpx.ErrorResponse
// @Failure     500 {object} httpx.ErrorResponse
// @Security    BearerAuth
// @Router      /payments/{paymentNo}/pay [post]
func (c *PaymentController) Pay(ctx *gin.Context) {
	session, err := c.paymentService.Pay(
		ctx.Request.Context(),
		authctx.MustUserID(ctx),
		ctx.Param("paymentNo"),
	)
	if err != nil {
		writePaymentError(ctx, "pay payment", err)
		return
	}
	ctx.JSON(http.StatusOK, newOrderPaymentResponse(session.Payment, session.CheckoutURL))
}

// Close closes an owned pending payment and cancels its order.
//
// @Summary     Close a payment
// @Description Close an owned pending payment, cancel its pending order, and release reserved inventory.
// @Tags        Payments
// @Produce     json
// @Param       paymentNo path string true "Payment number"
// @Success     200 {object} OrderPaymentResponse
// @Failure     400 {object} httpx.ErrorResponse
// @Failure     401 {object} httpx.ErrorResponse
// @Failure     404 {object} httpx.ErrorResponse
// @Failure     409 {object} httpx.ErrorResponse
// @Failure     502 {object} httpx.ErrorResponse
// @Failure     500 {object} httpx.ErrorResponse
// @Security    BearerAuth
// @Router      /payments/{paymentNo}/close [post]
func (c *PaymentController) Close(ctx *gin.Context) {
	payment, err := c.paymentService.Close(
		ctx.Request.Context(),
		authctx.MustUserID(ctx),
		ctx.Param("paymentNo"),
	)
	if err != nil {
		writePaymentError(ctx, "close payment", err)
		return
	}
	ctx.JSON(http.StatusOK, newOrderPaymentResponse(payment, ""))
}

func newOrderPaymentResponse(payment *domain.Payment, checkoutURL string) OrderPaymentResponse {
	response := OrderPaymentResponse{
		PaymentNo:              payment.PaymentNo,
		OrderID:                payment.OrderID,
		Provider:               payment.Provider,
		ProviderTransactionID:  payment.ProviderTransactionID,
		Status:                 string(payment.Status),
		AmountCents:            payment.AmountCents,
		CheckoutURL:            checkoutURL,
		AwaitingProviderResult: payment.AwaitingProviderResult && payment.Status != domain.PaymentStatusSucceeded,
		PaidAt:                 payment.PaidAt,
		CreatedAt:              payment.CreatedAt,
		UpdatedAt:              payment.UpdatedAt,
	}
	if payment.Refund != nil {
		response.Refund = &PaymentRefundResponse{
			RefundNo:         payment.Refund.RefundNo,
			AmountCents:      payment.Refund.AmountCents,
			Reason:           payment.Refund.Reason,
			Status:           string(payment.Refund.Status),
			ProviderRefundNo: payment.Refund.ProviderRefundNo,
			RefundedAt:       payment.Refund.RefundedAt,
			FailedAt:         payment.Refund.FailedAt,
			RetryStopped:     payment.Refund.RetryStoppedAt != nil,
			CreatedAt:        payment.Refund.CreatedAt,
			UpdatedAt:        payment.Refund.UpdatedAt,
		}
	}
	return response
}

func writePaymentError(ctx *gin.Context, operation string, err error) {
	switch {
	case errors.Is(err, domain.ErrInvalidOrderID):
		ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{Error: domain.ErrInvalidOrderID.Error()})
	case errors.Is(err, domain.ErrInvalidPaymentNo):
		ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{Error: domain.ErrInvalidPaymentNo.Error()})
	case errors.Is(err, domain.ErrInvalidRefundEventID):
		ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{Error: domain.ErrInvalidRefundEventID.Error()})
	case errors.Is(err, domain.ErrInvalidDeadRefundListQuery):
		ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{Error: domain.ErrInvalidDeadRefundListQuery.Error()})
	case errors.Is(err, domain.ErrInvalidCallback):
		ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{Error: domain.ErrInvalidCallback.Error()})
	case errors.Is(err, domain.ErrInvalidWebhookSignature),
		errors.Is(err, domain.ErrStaleWebhookSignature):
		ctx.JSON(http.StatusUnauthorized, httpx.ErrorResponse{Error: domain.ErrInvalidWebhookSignature.Error()})
	case errors.Is(err, domain.ErrPaymentNotFound):
		ctx.JSON(http.StatusNotFound, httpx.ErrorResponse{Error: domain.ErrPaymentNotFound.Error()})
	case errors.Is(err, domain.ErrRefundNotFound):
		ctx.JSON(http.StatusNotFound, httpx.ErrorResponse{Error: domain.ErrRefundNotFound.Error()})
	case errors.Is(err, domain.ErrOrderNotFound):
		ctx.JSON(http.StatusNotFound, httpx.ErrorResponse{Error: domain.ErrOrderNotFound.Error()})
	case errors.Is(err, domain.ErrOrderNotPayable):
		ctx.JSON(http.StatusConflict, httpx.ErrorResponse{Error: domain.ErrOrderNotPayable.Error()})
	case errors.Is(err, domain.ErrPaymentClosed):
		ctx.JSON(http.StatusConflict, httpx.ErrorResponse{Error: domain.ErrPaymentClosed.Error()})
	case errors.Is(err, domain.ErrPaymentConflict):
		ctx.JSON(http.StatusConflict, httpx.ErrorResponse{Error: domain.ErrPaymentConflict.Error()})
	case errors.Is(err, domain.ErrPaymentProviderUnavailable),
		errors.Is(err, domain.ErrPaymentProviderInvalid),
		errors.Is(err, domain.ErrPaymentProviderNotFound):
		slog.ErrorContext(ctx.Request.Context(), operation, "error", err)
		ctx.JSON(http.StatusBadGateway, httpx.ErrorResponse{Error: domain.ErrPaymentProviderUnavailable.Error()})
	default:
		slog.ErrorContext(ctx.Request.Context(), operation, "error", err)
		ctx.JSON(http.StatusInternalServerError, httpx.ErrorResponse{Error: domain.ErrInternalServer.Error()})
	}
}
