package auth

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"

	"pinshaoshao/internal/http/httpx"
	"pinshaoshao/internal/middleware"

	"github.com/gin-gonic/gin"
)

const (
	accountContextKey      = "mock.auth.account"
	sessionTokenContextKey = "mock.auth.session_token"
)

type authService interface {
	Login(ctx context.Context, username, password string) (string, error)
	Authenticate(ctx context.Context, token string) (*Account, error)
	Logout(ctx context.Context, token string) error
}

type Handler struct {
	service authService
}

func LocalIPOnly() gin.HandlerFunc {
	return func(c *gin.Context) {
		ip := net.ParseIP(c.RemoteIP())
		headers := c.Request.Header
		if ip == nil || !ip.IsLoopback() || len(headers.Values("Forwarded")) != 0 ||
			len(headers.Values("X-Forwarded-For")) != 0 || len(headers.Values("X-Real-IP")) != 0 {
			c.AbortWithStatusJSON(http.StatusForbidden, httpx.ErrorResponse{
				Error: "login is only available from localhost",
			})
			return
		}
		c.Next()
	}
}

func NewHandler(service authService) *Handler {
	return &Handler{service: service}
}

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func (h *Handler) Login(c *gin.Context) {
	var request loginRequest
	if err := c.ShouldBindJSON(&request); err != nil {
		c.JSON(http.StatusBadRequest, httpx.ErrorResponse{Error: ErrInvalidJSON.Error()})
		return
	}

	token, err := h.service.Login(c.Request.Context(), request.Username, request.Password)
	if err != nil {
		if errors.Is(err, ErrInvalidCredentials) {
			c.JSON(http.StatusUnauthorized, httpx.ErrorResponse{Error: ErrInvalidCredentials.Error()})
			return
		}
		slog.ErrorContext(c.Request.Context(), "login mock service", "error", err)
		c.JSON(http.StatusInternalServerError, httpx.ErrorResponse{Error: ErrInternalServer.Error()})
		return
	}
	c.Header("Cache-Control", "no-store")
	c.Header("Pragma", "no-cache")
	c.JSON(http.StatusOK, httpx.TokenResponse{Token: token})
}

func (h *Handler) Logout(c *gin.Context) {
	token, ok := SessionToken(c)
	if !ok {
		c.AbortWithStatusJSON(http.StatusUnauthorized, httpx.ErrorResponse{Error: ErrUnauthorized.Error()})
		return
	}
	httpx.Logout(c, token, h.service.Logout)
}

func (h *Handler) Middleware() gin.HandlerFunc {
	return middleware.SessionAuth[Account](h.service, middleware.SessionAuthConfig[Account]{
		Name:            "mock.auth",
		ContextKey:      accountContextKey,
		ContextTokenKey: sessionTokenContextKey,
		InvalidSession:  ErrInvalidSession,
		Unauthorized:    ErrUnauthorized,
		InternalServer:  ErrInternalServer,
	})
}

func SessionToken(c *gin.Context) (string, bool) {
	value, ok := c.Get(sessionTokenContextKey)
	if !ok {
		return "", false
	}
	token, ok := value.(string)
	return token, ok && token != ""
}
