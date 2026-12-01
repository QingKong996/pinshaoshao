package interfaces

import (
	"pinshaoshao/internal/feature/admin/domain"

	"pinshaoshao/internal/http/authctx"
	"pinshaoshao/internal/middleware"

	"github.com/gin-gonic/gin"
)

func AuthMiddleware(authenticator middleware.SessionAuthenticator[domain.Admin]) gin.HandlerFunc {
	return AuthMiddlewareWithGuards(authenticator, nil, nil)
}

func AuthMiddlewareWithGuards(
	authenticator middleware.SessionAuthenticator[domain.Admin],
	guard gin.HandlerFunc,
	unauthenticatedGuard gin.HandlerFunc,
) gin.HandlerFunc {
	return middleware.SessionAuth(authenticator, middleware.SessionAuthConfig[domain.Admin]{
		Name:                 "AdminAuth",
		ContextKey:           authctx.AdminSubjectKey,
		ContextTokenKey:      authctx.AdminTokenKey,
		InvalidSession:       domain.ErrInvalidSession,
		Banned:               domain.ErrInvalidSession,
		Unauthorized:         domain.ErrUnauthorized,
		InternalServer:       domain.ErrInternalServer,
		SubjectIDKey:         authctx.AdminIDKey,
		SubjectID:            func(admin *domain.Admin) int { return admin.ID },
		Guard:                guard,
		UnauthenticatedGuard: unauthenticatedGuard,
	})
}
