package ratelimit

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"net/http"
	"pinshaoshao/internal/http/authctx"
	"pinshaoshao/internal/http/httpx"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

var ErrTooManyRequests = errors.New("too many requests")

func APIEntryMiddleware(
	limiter EntryLimiter,
	isPublicRoute func(method, route string) bool,
	isWebhookRoute func(method, route string) bool,
) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !strings.HasPrefix(c.Request.URL.Path, "/api/") {
			return
		}

		route := c.FullPath()
		if route == "" {
			applyDualAccess(c, limiter.AcquirePublic, "public", "X-RateLimit-Unauthenticated", "unauthenticated-ip")
			return
		}
		if isWebhookRoute != nil && isWebhookRoute(c.Request.Method, route) {
			applyDualAccess(c, limiter.AcquireWebhook, "webhook", "X-RateLimit-Webhook", "webhook-ip")
			return
		}
		if isPublicRoute(c.Request.Method, route) {
			applyDualAccess(c, limiter.AcquirePublic, "public", "X-RateLimit-Unauthenticated", "unauthenticated-ip")
			return
		}
		applyAPITotal(c, limiter)
	}
}

func UnauthenticatedGuard(limiter UnauthenticatedLimiter) gin.HandlerFunc {
	return func(c *gin.Context) {
		decision, err := limiter.AcquireUnauthenticated(c.Request.Context(), c.ClientIP())
		if err != nil {
			slog.ErrorContext(c.Request.Context(), "apply unauthenticated rate limit", "client_ip", c.ClientIP(), "error", err)
			abortUnavailable(c)
			return
		}
		c.Header("X-RateLimit-Unauthenticated-Limit", strconv.Itoa(decision.Limit))
		c.Header("X-RateLimit-Unauthenticated-Remaining", strconv.Itoa(decision.Remaining))
		if !decision.Allowed {
			abortTooManyRequests(c, decision.RetryAfter, "unauthenticated-ip")
		}
	}
}

func PreflightMiddleware(limiter PublicLimiter) gin.HandlerFunc {
	return func(c *gin.Context) {
		if !strings.HasPrefix(c.Request.URL.Path, "/api/") {
			return
		}
		applyDualAccess(c, limiter.AcquirePublic, "public", "X-RateLimit-Unauthenticated", "unauthenticated-ip")
	}
}

func UserMiddleware(limiter Limiter) gin.HandlerFunc {
	return principalMiddleware(limiter, RoleUser, authctx.UserID)
}

func ShopMiddleware(limiter Limiter) gin.HandlerFunc {
	return principalMiddleware(limiter, RoleShop, authctx.ShopID)
}

func AdminMiddleware(limiter Limiter) gin.HandlerFunc {
	return principalMiddleware(limiter, RoleAdmin, authctx.AdminID)
}

func principalMiddleware(
	limiter Limiter,
	role Role,
	subjectID func(*gin.Context) (int, bool),
) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, ok := subjectID(c)
		if !ok {
			slog.ErrorContext(c.Request.Context(), "resolve rate limit principal", "role", role)
			abortUnavailable(c)
			return
		}

		route := c.FullPath()
		if route == "" {
			slog.ErrorContext(c.Request.Context(), "resolve rate limit route")
			abortUnavailable(c)
			return
		}

		decision, err := limiter.Acquire(c.Request.Context(), Principal{
			Role:   role,
			ID:     id,
			Method: c.Request.Method,
			Route:  route,
		})
		if err != nil {
			slog.ErrorContext(c.Request.Context(), "apply rate limit", "role", role, "subject_id", id, "error", err)
			abortUnavailable(c)
			return
		}

		c.Header("X-RateLimit-Api-Limit", strconv.Itoa(decision.PrimaryLimit))
		c.Header("X-RateLimit-Api-Remaining", strconv.Itoa(decision.PrimaryRemaining))
		c.Header("X-RateLimit-Subject-Limit", strconv.Itoa(decision.SecondaryLimit))
		c.Header("X-RateLimit-Subject-Remaining", strconv.Itoa(decision.SecondaryRemaining))
		if decision.Allowed {
			c.Header("X-RateLimit-Policy", "api, subject")
			return
		}

		layer := "subject"
		if decision.Layer == LayerAPI {
			layer = "api"
		}
		abortTooManyRequests(c, decision.RetryAfter, layer)
	}
}

func applyAPITotal(c *gin.Context, limiter EntryLimiter) {
	decision, err := limiter.AcquireAPI(c.Request.Context())
	if err != nil {
		slog.ErrorContext(c.Request.Context(), "apply API total rate limit", "error", err)
		abortUnavailable(c)
		return
	}

	c.Header("X-RateLimit-Api-Total-Limit", strconv.Itoa(decision.Limit))
	c.Header("X-RateLimit-Api-Total-Remaining", strconv.Itoa(decision.Remaining))
	if !decision.Allowed {
		abortTooManyRequests(c, decision.RetryAfter, "api-total")
	}
}

func applyDualAccess(
	c *gin.Context,
	acquire func(ctx context.Context, ip string) (DualWindowDecision, error),
	label string,
	secondaryHeaderPrefix string,
	secondaryPolicy string,
) {
	decision, err := acquire(c.Request.Context(), c.ClientIP())
	if err != nil {
		slog.ErrorContext(
			c.Request.Context(),
			"apply "+label+" rate limit",
			"client_ip",
			c.ClientIP(),
			"error",
			err,
		)
		abortUnavailable(c)
		return
	}

	c.Header("X-RateLimit-Api-Total-Limit", strconv.Itoa(decision.PrimaryLimit))
	c.Header("X-RateLimit-Api-Total-Remaining", strconv.Itoa(decision.PrimaryRemaining))
	if decision.Layer == LayerPrimary {
		abortTooManyRequests(c, decision.RetryAfter, "api-total")
		return
	}

	c.Header(secondaryHeaderPrefix+"-Limit", strconv.Itoa(decision.SecondaryLimit))
	c.Header(secondaryHeaderPrefix+"-Remaining", strconv.Itoa(decision.SecondaryRemaining))
	if !decision.Allowed {
		abortTooManyRequests(c, decision.RetryAfter, secondaryPolicy)
	}
}

func abortUnavailable(ctx *gin.Context) {
	ctx.Header("Retry-After", "1")
	ctx.AbortWithStatusJSON(http.StatusServiceUnavailable, httpx.ErrorResponse{Error: "rate limiting is unavailable"})
}

func abortTooManyRequests(c *gin.Context, retryAfter time.Duration, policy string) {
	retryAfterSeconds := max(1, int64(math.Ceil(retryAfter.Seconds())))
	c.Header("X-RateLimit-Policy", policy)
	c.Header("Retry-After", strconv.FormatInt(retryAfterSeconds, 10))
	c.AbortWithStatusJSON(http.StatusTooManyRequests, httpx.ErrorResponse{
		Error: ErrTooManyRequests.Error(),
	})
}
