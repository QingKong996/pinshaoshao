package handler

import (
	"context"
	"net/http"
	"time"

	"pinshaoshao/internal/mock/payment/model"
	"pinshaoshao/internal/mock/webhookstore"

	"github.com/gin-gonic/gin"
)

type NotificationStore interface {
	ListByParentKey(ctx context.Context, paymentNo string) ([]*webhookstore.Record, error)
	RetryByEventType(ctx context.Context, paymentNo string, eventType string, now time.Time) (*webhookstore.Record, error)
}

type WebhookHandler struct {
	payments      PaymentService
	notifications NotificationStore
}

func NewWebhookHandler(
	paymentService PaymentService,
	notifications NotificationStore,
) *WebhookHandler {
	return &WebhookHandler{
		payments:      paymentService,
		notifications: notifications,
	}
}

func (h *WebhookHandler) List(ctx *gin.Context) {
	paymentNo := ctx.Param("paymentNo")
	if _, err := h.payments.Get(ctx.Request.Context(), paymentNo); err != nil {
		writeMockPaymentError(ctx, "get mock payment notifications", err)
		return
	}

	notifications, err := h.notifications.ListByParentKey(ctx.Request.Context(), paymentNo)
	if err != nil {
		writeMockPaymentError(ctx, "list mock payment notifications", err)
		return
	}
	ctx.JSON(http.StatusOK, webhookstore.NewNotificationListResponse(notifications))
}

func (h *WebhookHandler) Retry(ctx *gin.Context) {
	paymentNo := ctx.Param("paymentNo")
	if _, err := h.payments.Get(ctx.Request.Context(), paymentNo); err != nil {
		writeMockPaymentError(ctx, "get mock payment notification for retry", err)
		return
	}

	notification, err := h.notifications.RetryByEventType(
		ctx.Request.Context(),
		paymentNo,
		model.EventTypePaymentPaid,
		time.Now().UTC(),
	)
	if err != nil {
		writeMockPaymentError(ctx, "retry mock payment notification", err)
		return
	}
	ctx.JSON(http.StatusOK, webhookstore.NewNotificationResponse(notification))
}
