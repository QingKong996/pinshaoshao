package address

import (
	"pinshaoshao/internal/database"
	"pinshaoshao/internal/feature/address/infrastructure"
	"pinshaoshao/internal/feature/address/interface"

	"pinshaoshao/internal/feature/address/application"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Module struct {
	controller *interfaces.AddressController
}

func NewModule(pool *pgxpool.Pool) *Module {
	addressRepository := infrastructure.NewAddressRepository(pool)
	addressService := application.NewAddressService(
		addressRepository,
		database.NewTransactor(pool),
	)
	return &Module{
		controller: interfaces.NewAddressController(addressService),
	}
}

func (m *Module) Register(r *gin.Engine, authMiddleware gin.HandlerFunc) {
	interfaces.Register(r, authMiddleware, m.controller)
}
