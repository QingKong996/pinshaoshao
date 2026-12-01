package admin

import (
	"pinshaoshao/internal/feature/admin/application"
	"pinshaoshao/internal/feature/admin/infrastructure"
	"pinshaoshao/internal/feature/admin/interface"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Module struct {
	controller *interfaces.AdminController
	service    *application.AdminService
}

func NewModule(
	pool *pgxpool.Pool,
	users application.UserStatusManager,
	shops application.ShopStatusManager,
) *Module {
	repository := infrastructure.NewAdminRepository(pool)
	service := application.NewAdminService(repository, users, shops)
	return &Module{
		controller: interfaces.NewAdminController(service),
		service:    service,
	}
}

func (m *Module) AuthMiddleware() gin.HandlerFunc {
	return interfaces.AuthMiddleware(m.service)
}

func (m *Module) AuthMiddlewareWithGuards(
	guard gin.HandlerFunc,
	unauthenticatedGuard gin.HandlerFunc,
) gin.HandlerFunc {
	return interfaces.AuthMiddlewareWithGuards(m.service, guard, unauthenticatedGuard)
}

func (m *Module) Register(r *gin.Engine, authMiddleware gin.HandlerFunc) {
	interfaces.Register(r, authMiddleware, m.controller)
}
