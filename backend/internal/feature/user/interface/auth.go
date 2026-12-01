package interfaces

import (
	"pinshaoshao/internal/feature/user/domain"

	"pinshaoshao/internal/http/authctx"
	"pinshaoshao/internal/middleware"

	"github.com/gin-gonic/gin"
)

// AuthMiddleware validates a user session token and stores the user on the context.
func AuthMiddleware(authenticator middleware.SessionAuthenticator[domain.User]) gin.HandlerFunc {
	return AuthMiddlewareWithGuards(authenticator, nil, nil)
}

// AuthMiddlewareWithGuards validates a user session before running the configured guards.
func AuthMiddlewareWithGuards(
	authenticator middleware.SessionAuthenticator[domain.User],
	guard gin.HandlerFunc,
	unauthenticatedGuard gin.HandlerFunc,
) gin.HandlerFunc {
	return middleware.SessionAuth(authenticator, middleware.SessionAuthConfig[domain.User]{
		Name:                 "UserAuth",
		ContextKey:           authctx.UserSubjectKey,
		ContextTokenKey:      authctx.UserTokenKey,
		InvalidSession:       domain.ErrInvalidSession,
		Banned:               domain.ErrUserBanned,
		Unauthorized:         domain.ErrUnauthorized,
		InternalServer:       domain.ErrInternalServer,
		SubjectIDKey:         authctx.UserIDKey,
		SubjectID:            func(user *domain.User) int { return user.ID },
		Guard:                guard,
		UnauthenticatedGuard: unauthenticatedGuard,
	})
}

// CurrentUser returns the user set by AuthMiddleware.
func CurrentUser(c *gin.Context) (*domain.User, bool) {
	return authctx.Subject[domain.User](c, authctx.UserSubjectKey)
}

// UserSessionToken returns the raw session token set by AuthMiddleware.
func UserSessionToken(c *gin.Context) (string, bool) {
	return authctx.Token(c, authctx.UserTokenKey)
}

// MustUserSessionToken returns the raw session token set by AuthMiddleware. It
// panics when the route is not protected by AuthMiddleware, which is a routing bug.
func MustUserSessionToken(c *gin.Context) string {
	return authctx.MustToken(c, authctx.UserTokenKey, "user.MustUserSessionToken: route is not protected by AuthMiddleware")
}
