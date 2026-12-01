package interfaces

import (
	"pinshaoshao/internal/feature/shop/domain"

	"pinshaoshao/internal/http/authctx"
	"pinshaoshao/internal/middleware"

	"github.com/gin-gonic/gin"
)

// AuthMiddleware validates a shop session token and stores the shop on the context.
func AuthMiddleware(authenticator middleware.SessionAuthenticator[domain.Shop]) gin.HandlerFunc {
	return AuthMiddlewareWithGuards(authenticator, nil, nil)
}

// AuthMiddlewareWithGuards validates a shop session before running the configured guards.
func AuthMiddlewareWithGuards(
	authenticator middleware.SessionAuthenticator[domain.Shop],
	guard gin.HandlerFunc,
	unauthenticatedGuard gin.HandlerFunc,
) gin.HandlerFunc {
	return middleware.SessionAuth(authenticator, middleware.SessionAuthConfig[domain.Shop]{
		Name:                 "ShopAuth",
		ContextKey:           authctx.ShopSubjectKey,
		ContextTokenKey:      authctx.ShopTokenKey,
		InvalidSession:       domain.ErrInvalidShopSession,
		Banned:               domain.ErrShopBanned,
		Unauthorized:         domain.ErrUnauthorized,
		InternalServer:       domain.ErrInternalServer,
		SubjectIDKey:         authctx.ShopIDKey,
		SubjectID:            func(shop *domain.Shop) int { return shop.ID },
		Guard:                guard,
		UnauthenticatedGuard: unauthenticatedGuard,
	})
}

// CurrentShop returns the shop set by AuthMiddleware.
func CurrentShop(c *gin.Context) (*domain.Shop, bool) {
	return authctx.Subject[domain.Shop](c, authctx.ShopSubjectKey)
}

// MustCurrentShop returns the shop set by AuthMiddleware. It panics when the route
// is not protected by AuthMiddleware, which is a routing bug.
func MustCurrentShop(c *gin.Context) *domain.Shop {
	shop, ok := CurrentShop(c)
	if !ok {
		panic("shop.MustCurrentShop: route is not protected by AuthMiddleware")
	}
	return shop
}

// ShopSessionToken returns the raw session token set by AuthMiddleware.
func ShopSessionToken(c *gin.Context) (string, bool) {
	return authctx.Token(c, authctx.ShopTokenKey)
}

// MustShopSessionToken returns the raw session token set by AuthMiddleware. It
// panics when the route is not protected by AuthMiddleware, which is a routing bug.
func MustShopSessionToken(c *gin.Context) string {
	return authctx.MustToken(c, authctx.ShopTokenKey, "shop.MustShopSessionToken: route is not protected by AuthMiddleware")
}
