package admin

import (
	"pinshaoshao/internal/feature/admin/apperr"
	"pinshaoshao/internal/feature/admin/model"
	"pinshaoshao/internal/http/authctx"
	"pinshaoshao/internal/middleware"

	"github.com/gin-gonic/gin"
)

func AuthMiddleware(authenticator SessionAuthenticator) gin.HandlerFunc {
	return AuthMiddlewareWithGuards(authenticator, nil, nil)
}

func AuthMiddlewareWithGuards(
	authenticator SessionAuthenticator,
	guard gin.HandlerFunc,
	unauthenticatedGuard gin.HandlerFunc,
) gin.HandlerFunc {
	return middleware.SessionAuth(authenticator, middleware.SessionAuthConfig[model.Admin]{
		Name:                 "AdminAuth",
		ContextKey:           authctx.AdminSubjectKey,
		ContextTokenKey:      authctx.AdminTokenKey,
		InvalidSession:       apperr.ErrInvalidSession,
		Banned:               apperr.ErrInvalidSession,
		Unauthorized:         apperr.ErrUnauthorized,
		InternalServer:       apperr.ErrInternalServer,
		SubjectIDKey:         authctx.AdminIDKey,
		SubjectID:            func(admin *model.Admin) int { return admin.ID },
		Guard:                guard,
		UnauthenticatedGuard: unauthenticatedGuard,
	})
}
