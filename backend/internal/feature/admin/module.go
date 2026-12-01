package admin

import (
	"context"

	admincontroller "pinshaoshao/internal/feature/admin/controller"
	adminmodel "pinshaoshao/internal/feature/admin/model"
	adminrepository "pinshaoshao/internal/feature/admin/repository"
	adminservice "pinshaoshao/internal/feature/admin/service"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
)

type SessionAuthenticator interface {
	Authenticate(ctx context.Context, token string) (*adminmodel.Admin, error)
}

type Module struct {
	controller *admincontroller.AdminController
	service    *adminservice.AdminService
}

func NewModule(
	pool *pgxpool.Pool,
	users adminservice.UserStatusManager,
	shops adminservice.ShopStatusManager,
) *Module {
	repository := adminrepository.NewAdminRepository(pool)
	service := adminservice.NewAdminService(repository, users, shops)
	return &Module{
		controller: admincontroller.NewAdminController(service),
		service:    service,
	}
}

func (m *Module) AuthMiddleware() gin.HandlerFunc {
	return AuthMiddleware(m.service)
}

func (m *Module) AuthMiddlewareWithGuards(
	guard gin.HandlerFunc,
	unauthenticatedGuard gin.HandlerFunc,
) gin.HandlerFunc {
	return AuthMiddlewareWithGuards(m.service, guard, unauthenticatedGuard)
}

func (m *Module) Register(r *gin.Engine, authMiddleware gin.HandlerFunc) {
	group := r.Group("/api/v1/admin")
	group.POST("/login", m.controller.Login)

	protected := group.Group("")
	protected.Use(authMiddleware)
	protected.POST("/logout", m.controller.Logout)
	protected.GET("/users", m.controller.ListUsers)
	protected.PATCH("/users/:userID/status", m.controller.UpdateUserStatus)
	protected.GET("/shops", m.controller.ListShops)
	protected.GET("/shops/:shopID", m.controller.GetShop)
	protected.PATCH("/shops/:shopID/status", m.controller.UpdateShopStatus)
	protected.GET("/shops/:shopID/categories", m.controller.ListShopCategories)
	protected.GET("/shops/:shopID/products", m.controller.ListShopProducts)
	protected.GET("/shops/:shopID/inventory", m.controller.ListShopInventory)
}
