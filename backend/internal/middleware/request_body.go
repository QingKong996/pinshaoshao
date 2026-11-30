package middleware

import (
	"bytes"
	"errors"
	"io"
	"net/http"

	"pinshaoshao/internal/http/httpx"

	"github.com/gin-gonic/gin"
)

const (
	DefaultRequestBodyLimit  int64 = 1 << 20
	requestBodyTooLargeError       = "request body too large"
	invalidRequestBodyError        = "invalid request body"
)

func RequestBodyLimit(maxBytes int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Body == nil || c.Request.Body == http.NoBody {
			c.Next()
			return
		}
		if c.Request.ContentLength > maxBytes {
			c.AbortWithStatusJSON(http.StatusRequestEntityTooLarge, httpx.ErrorResponse{
				Error: requestBodyTooLargeError,
			})
			return
		}

		limited := http.MaxBytesReader(c.Writer, c.Request.Body, maxBytes)
		body, err := io.ReadAll(limited)
		_ = limited.Close()
		if err != nil {
			var maxBytesErr *http.MaxBytesError
			if errors.As(err, &maxBytesErr) {
				c.AbortWithStatusJSON(http.StatusRequestEntityTooLarge, httpx.ErrorResponse{
					Error: requestBodyTooLargeError,
				})
				return
			}
			c.AbortWithStatusJSON(http.StatusBadRequest, httpx.ErrorResponse{
				Error: invalidRequestBodyError,
			})
			return
		}
		c.Request.Body = io.NopCloser(bytes.NewReader(body))
		c.Next()
	}
}
