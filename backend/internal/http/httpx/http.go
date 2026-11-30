package httpx

import (
	"io"
	"net/http"
	"strconv"
	"time"

	"pinshaoshao/internal/webhooksig"

	"github.com/gin-gonic/gin"
)

const MaxWebhookBytes = 1 << 20

// PageResponse is the standard paginated list envelope.
type PageResponse[T any] struct {
	Items      []T   `json:"items"`
	Page       int   `json:"page"`
	PageSize   int   `json:"page_size"`
	Total      int64 `json:"total"`
	TotalPages int   `json:"total_pages"`
}

func NewPageResponse[T any](items []T, page int, pageSize int, total int64) PageResponse[T] {
	if items == nil {
		items = make([]T, 0)
	}
	totalPages := 0
	if pageSize > 0 && total > 0 {
		totalPages = int((total + int64(pageSize) - 1) / int64(pageSize))
	}
	return PageResponse[T]{
		Items:      items,
		Page:       page,
		PageSize:   pageSize,
		Total:      total,
		TotalPages: totalPages,
	}
}

// PathID parses a strictly positive integer path parameter.
func PathID(c *gin.Context, name string) (int, bool) {
	id, err := strconv.Atoi(c.Param(name))
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}

// ReadVerifiedWebhook reads a bounded webhook body and validates its HMAC signature.
func ReadVerifiedWebhook(
	c *gin.Context,
	secret string,
	timestampHeader string,
	signatureHeader string,
	now time.Time,
	tolerance time.Duration,
	invalidBodyErr error,
	invalidSigErr error,
) ([]byte, bool) {
	body, err := io.ReadAll(io.LimitReader(c.Request.Body, MaxWebhookBytes))
	if err != nil {
		c.JSON(http.StatusBadRequest, ErrorResponse{Error: invalidBodyErr.Error()})
		return nil, false
	}
	if err := webhooksig.Verify(
		secret,
		c.GetHeader(timestampHeader),
		c.GetHeader(signatureHeader),
		body,
		now,
		tolerance,
	); err != nil {
		c.JSON(http.StatusUnauthorized, ErrorResponse{Error: invalidSigErr.Error()})
		return nil, false
	}
	return body, true
}
