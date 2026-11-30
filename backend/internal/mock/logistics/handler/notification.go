package handler

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"pinshaoshao/internal/mock/logistics/model"
	"pinshaoshao/internal/mock/webhookstore"

	"github.com/gin-gonic/gin"
)

type NotificationStore interface {
	ListByParentKey(ctx context.Context, shipmentNo string) ([]*webhookstore.Record, error)
	RetryByID(ctx context.Context, shipmentNo string, notificationID int64, now time.Time) (*webhookstore.Record, error)
}

type NotificationHandler struct {
	shipments     ShipmentService
	notifications NotificationStore
}

func NewNotificationHandler(
	shipmentService ShipmentService,
	notifications NotificationStore,
) *NotificationHandler {
	return &NotificationHandler{
		shipments:     shipmentService,
		notifications: notifications,
	}
}

func (h *NotificationHandler) List(ctx *gin.Context) {
	shipmentNo := ctx.Param("shipmentNo")
	if _, err := h.shipments.Get(ctx.Request.Context(), shipmentNo); err != nil {
		writeMockLogisticsError(ctx, "get mock shipment notifications", err)
		return
	}
	notifications, err := h.notifications.ListByParentKey(ctx.Request.Context(), shipmentNo)
	if err != nil {
		writeMockLogisticsError(ctx, "list mock shipment notifications", err)
		return
	}
	ctx.JSON(http.StatusOK, webhookstore.NewNotificationListResponse(notifications))
}

func (h *NotificationHandler) Retry(ctx *gin.Context) {
	shipmentNo := ctx.Param("shipmentNo")
	if _, err := h.shipments.Get(ctx.Request.Context(), shipmentNo); err != nil {
		writeMockLogisticsError(ctx, "get mock shipment notification for retry", err)
		return
	}
	notificationID, err := strconv.ParseInt(ctx.Param("notificationID"), 10, 64)
	if err != nil || notificationID <= 0 {
		writeMockLogisticsError(ctx, "retry mock shipment notification", model.ErrInvalidNotificationID)
		return
	}

	notification, err := h.notifications.RetryByID(
		ctx.Request.Context(),
		shipmentNo,
		notificationID,
		time.Now().UTC(),
	)
	if err != nil {
		writeMockLogisticsError(ctx, "retry mock shipment notification", err)
		return
	}
	ctx.JSON(http.StatusOK, webhookstore.NewNotificationResponse(notification))
}

func (h *NotificationHandler) WebhookSink(ctx *gin.Context) {
	ctx.Status(http.StatusNoContent)
}
