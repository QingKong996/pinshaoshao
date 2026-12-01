package interfaces

import (
	"errors"
	"log/slog"
	"net/http"

	"pinshaoshao/internal/feature/logistics/domain"
	"pinshaoshao/internal/http/httpx"

	"github.com/gin-gonic/gin"
)

func writeLogisticsError(ctx *gin.Context, operation string, err error) {
	switch {
	case errors.Is(err, domain.ErrInvalidSubOrderID),
		errors.Is(err, domain.ErrInvalidShipmentNo),
		errors.Is(err, domain.ErrInvalidShipmentList),
		errors.Is(err, domain.ErrInvalidShipmentInput),
		errors.Is(err, domain.ErrInvalidCallback):
		ctx.JSON(http.StatusBadRequest, httpx.ErrorResponse{Error: err.Error()})
	case errors.Is(err, domain.ErrInvalidWebhookSignature):
		ctx.JSON(http.StatusUnauthorized, httpx.ErrorResponse{Error: domain.ErrInvalidWebhookSignature.Error()})
	case errors.Is(err, domain.ErrShipmentNotFound):
		ctx.JSON(http.StatusNotFound, httpx.ErrorResponse{Error: domain.ErrShipmentNotFound.Error()})
	case errors.Is(err, domain.ErrOrderNotShippable),
		errors.Is(err, domain.ErrShipmentConflict):
		ctx.JSON(http.StatusConflict, httpx.ErrorResponse{Error: err.Error()})
	case errors.Is(err, domain.ErrProviderUnavailable),
		errors.Is(err, domain.ErrProviderInvalid):
		slog.ErrorContext(ctx.Request.Context(), operation, "error", err)
		ctx.JSON(http.StatusBadGateway, httpx.ErrorResponse{Error: domain.ErrProviderUnavailable.Error()})
	default:
		slog.ErrorContext(ctx.Request.Context(), operation, "error", err)
		ctx.JSON(http.StatusInternalServerError, httpx.ErrorResponse{Error: domain.ErrInternalServer.Error()})
	}
}
