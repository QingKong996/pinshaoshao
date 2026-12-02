package interfaces

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"pinshaoshao/internal/feature/payment/application"
	"pinshaoshao/internal/feature/payment/domain"
	"pinshaoshao/internal/http/httpx"

	"github.com/gin-gonic/gin"
)

const opsUnauthorizedMessage = "unauthorized"

type OperationsService interface {
	RetryReconciliation(ctx context.Context, paymentNo string) error
	RetryRefund(ctx context.Context, paymentNo string) error
	RetryDuplicateRefund(ctx context.Context, paymentNo string, eventID int64) error
	ListDeadDuplicateRefunds(ctx context.Context, page int, pageSize int) ([]application.DeadDuplicateRefund, int64, error)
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

type deadDuplicateRefundListQuery struct {
	Page     int `form:"page,default=1"`
	PageSize int `form:"page_size,default=10"`
}

type deadDuplicateRefundResponse struct {
	EventID               int64     `json:"event_id"`
	PaymentNo             string    `json:"payment_no"`
	RefundNo              string    `json:"refund_no"`
	ProviderTransactionID string    `json:"provider_transaction_id"`
	Attempts              int       `json:"attempts"`
	LastError             string    `json:"last_error"`
	DeadAt                time.Time `json:"dead_at"`
}

func (controller *OperationsController) ListDeadDuplicateRefunds(ctx *gin.Context) {
	var query deadDuplicateRefundListQuery
	if err := ctx.ShouldBindQuery(&query); err != nil {
		writePaymentError(ctx, "list dead duplicate refunds", domain.ErrInvalidDeadRefundListQuery)
		return
	}
	refunds, total, err := controller.service.ListDeadDuplicateRefunds(ctx.Request.Context(), query.Page, query.PageSize)
	if err != nil {
		writePaymentError(ctx, "list dead duplicate refunds", err)
		return
	}
	items := make([]deadDuplicateRefundResponse, 0, len(refunds))
	for _, refund := range refunds {
		items = append(items, deadDuplicateRefundResponse(refund))
	}
	ctx.JSON(http.StatusOK, httpx.NewPageResponse(items, query.Page, query.PageSize, total))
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
