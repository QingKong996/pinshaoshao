package user

import (
	"pinshaoshao/internal/feature/user/infrastructure"
	"pinshaoshao/internal/feature/user/interface"

	"pinshaoshao/internal/database"

	"pinshaoshao/internal/feature/user/application"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Module wires the user feature and owns its routes.
type Module struct {
	controller *interfaces.UserController
	service    *application.UserService
}

// NewModule builds the user feature from its dependencies.
func NewModule(pool *pgxpool.Pool) *Module {
	userRepository := infrastructure.NewUserRepository(pool)
	userService := application.NewUserService(
		userRepository,
		database.NewTransactor(pool),
	)
	return &Module{
		controller: interfaces.NewUserController(userService),
		service:    userService,
	}
}

// AuthMiddleware protects user routes with the module's session authenticator.
func (m *Module) AuthMiddleware() gin.HandlerFunc {
	return interfaces.AuthMiddleware(m.service)
}

func (m *Module) AdminStatusManager() *application.UserService {
	return m.service
}

// AuthMiddlewareWithGuards protects user routes with authentication and guards.
func (m *Module) AuthMiddlewareWithGuards(
	guard gin.HandlerFunc,
	unauthenticatedGuard gin.HandlerFunc,
) gin.HandlerFunc {
	return interfaces.AuthMiddlewareWithGuards(m.service, guard, unauthenticatedGuard)
}

// Register mounts the user routes on the engine.
func (m *Module) Register(r *gin.Engine, authMiddleware gin.HandlerFunc) {
	interfaces.Register(r, authMiddleware, m.controller)
}
