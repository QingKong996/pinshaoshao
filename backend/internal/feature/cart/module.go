package cart

import (
	"pinshaoshao/internal/database"
	"pinshaoshao/internal/feature/cart/application/checkoutport"
	"pinshaoshao/internal/feature/cart/infrastructure"
	"pinshaoshao/internal/feature/cart/interface"

	"pinshaoshao/internal/feature/cart/application"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Module struct {
	controller *interfaces.CartController
	checkout   checkoutport.Checkout
}

func NewModule(pool *pgxpool.Pool) *Module {
	cartRepository := infrastructure.NewCartRepository(pool)
	cartService := application.NewCartService(cartRepository, database.NewTransactor(pool))
	return &Module{
		controller: interfaces.NewCartController(cartService),
		checkout:   cartRepository,
	}
}

func (m *Module) Checkout() checkoutport.Checkout {
	return m.checkout
}

func (m *Module) Register(r *gin.Engine, authMiddleware gin.HandlerFunc) {
	interfaces.Register(r, authMiddleware, m.controller)
}
