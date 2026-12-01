package interfaces

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"pinshaoshao/internal/feature/payment/domain"
	"pinshaoshao/internal/http/httpx"

	"github.com/gin-gonic/gin"
)

const opsUnauthorizedMessage = "unauthorized"

type OperationsService interface {
	RetryReconciliation(ctx context.Context, paymentNo string) error
	RetryRefund(ctx context.Context, paymentNo string) error
	RetryDuplicateRefund(ctx context.Context, paymentNo string, eventID int64) error
}

type OperationsController struct {
	service OperationsService
}

func NewOperationsController(service OperationsService) *OperationsController {
	return &OperationsController{service: service}
}

func OpsAuthMiddleware(token string) gin.HandlerFunc {
	expected := sha256.Sum256([]byte(token))
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")

		provided, ok := opsBearerToken(c.GetHeader("Authorization"))
		if !ok {
			abortOpsUnauthorized(c)
			return
		}
		actual := sha256.Sum256([]byte(provided))
		if subtle.ConstantTimeCompare(expected[:], actual[:]) != 1 {
			abortOpsUnauthorized(c)
			return
		}
		c.Next()
	}
}

func (c *OperationsController) RetryReconciliation(ctx *gin.Context) {
	paymentNo := ctx.Param("paymentNo")
	if err := c.service.RetryReconciliation(ctx.Request.Context(), paymentNo); err != nil {
		writePaymentError(ctx, "retry payment reconciliation", err)
		return
	}
	slog.InfoContext(
		ctx.Request.Context(),
		"payment reconciliation retry scheduled",
		"payment_no",
		paymentNo,
	)
	ctx.Status(http.StatusAccepted)
}

func (c *OperationsController) RetryRefund(ctx *gin.Context) {
	paymentNo := ctx.Param("paymentNo")
	if err := c.service.RetryRefund(ctx.Request.Context(), paymentNo); err != nil {
		writePaymentError(ctx, "retry payment refund", err)
		return
	}
	slog.InfoContext(
		ctx.Request.Context(),
		"payment refund retry scheduled",
		"payment_no",
		paymentNo,
	)
	ctx.Status(http.StatusAccepted)
}

func (c *OperationsController) RetryDuplicateRefund(ctx *gin.Context) {
	eventID, err := strconv.ParseInt(ctx.Param("eventID"), 10, 64)
	if err != nil || eventID <= 0 {
		writePaymentError(ctx, "retry duplicate payment refund", domain.ErrInvalidRefundEventID)
		return
	}
	paymentNo := ctx.Param("paymentNo")
	if err := c.service.RetryDuplicateRefund(ctx.Request.Context(), paymentNo, eventID); err != nil {
		writePaymentError(ctx, "retry duplicate payment refund", err)
		return
	}
	slog.InfoContext(ctx.Request.Context(), "duplicate payment refund retry scheduled", "payment_no", paymentNo, "event_id", eventID)
	ctx.Status(http.StatusAccepted)
}

func opsBearerToken(header string) (string, bool) {
	scheme, token, ok := strings.Cut(header, " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return "", false
	}
	token = strings.TrimSpace(token)
	if token == "" || strings.ContainsAny(token, " \t\r\n") {
		return "", false
	}
	return token, true
}

func abortOpsUnauthorized(c *gin.Context) {
	c.Header("WWW-Authenticate", "Bearer")
	c.AbortWithStatusJSON(http.StatusUnauthorized, httpx.ErrorResponse{
		Error: opsUnauthorizedMessage,
	})
}
