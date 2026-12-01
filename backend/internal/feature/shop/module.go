package shop

import (
	"pinshaoshao/internal/feature/shop/infrastructure"
	"pinshaoshao/internal/feature/shop/interface"

	"pinshaoshao/internal/database"

	"pinshaoshao/internal/feature/shop/application"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Module wires the shop feature and owns its routes.
type Module struct {
	shopController      *interfaces.ShopController
	dashboardController *interfaces.DashboardController
	service             *application.ShopService
}

// NewModule builds the shop feature from its dependencies.
func NewModule(pool *pgxpool.Pool) *Module {
	shopRepository := infrastructure.NewShopRepository(pool)
	shopService := application.NewShopService(
		shopRepository,
		database.NewTransactor(pool),
	)
	dashboardRepository := infrastructure.NewDashboardRepository(pool)
	return &Module{
		shopController:      interfaces.NewShopController(shopService),
		dashboardController: interfaces.NewDashboardController(dashboardRepository),
		service:             shopService,
	}
}

// AuthMiddleware protects shop routes with the module's session authenticator.
func (m *Module) AuthMiddleware() gin.HandlerFunc {
	return interfaces.AuthMiddleware(m.service)
}

func (m *Module) AdminStatusManager() *application.ShopService {
	return m.service
}

// AuthMiddlewareWithGuards protects shop routes with authentication and guards.
func (m *Module) AuthMiddlewareWithGuards(
	guard gin.HandlerFunc,
	unauthenticatedGuard gin.HandlerFunc,
) gin.HandlerFunc {
	return interfaces.AuthMiddlewareWithGuards(m.service, guard, unauthenticatedGuard)
}

// Register mounts the shop routes on the engine.
func (m *Module) Register(r *gin.Engine, authMiddleware gin.HandlerFunc) {
	interfaces.Register(r, authMiddleware, m.shopController, m.dashboardController)
}
