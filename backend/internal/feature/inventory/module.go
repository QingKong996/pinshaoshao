package inventory

import (
	cancelport "pinshaoshao/internal/coordination/cancellation/port"
	"pinshaoshao/internal/database"
	"pinshaoshao/internal/feature/inventory/application"
	"pinshaoshao/internal/feature/inventory/application/stockport"
	"pinshaoshao/internal/feature/inventory/infrastructure"
	"pinshaoshao/internal/feature/inventory/interface"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Module wires the inventory feature and owns its routes.
type Module struct {
	controller  *interfaces.InventoryController
	lifecycle   stockport.Lifecycle
	reservation stockport.Reservation
}

// NewModule builds the inventory feature from its dependencies.
func NewModule(pool *pgxpool.Pool) *Module {
	inventoryRepository := infrastructure.NewInventoryRepository(pool)
	inventoryService := application.NewInventoryService(
		inventoryRepository,
		database.NewTransactor(pool),
	)
	stock := interfaces.NewStockAdapter(inventoryService)
	return &Module{
		controller:  interfaces.NewInventoryController(inventoryService),
		lifecycle:   stock,
		reservation: stock,
	}
}

// Lifecycle returns the inventory operations used by catalog writes.
func (m *Module) Lifecycle() stockport.Lifecycle {
	return m.lifecycle
}

// Reservation returns the stock operations used by order placement and cancellation.
func (m *Module) Reservation() stockport.Reservation {
	return m.reservation
}

// CancellationReservation returns the stock release operation used by cancellation.
func (m *Module) CancellationReservation() cancelport.Reservation {
	return interfaces.NewCancellationReservation(m.reservation)
}

// Register mounts the inventory routes on the engine.
func (m *Module) Register(r *gin.Engine, authMiddleware gin.HandlerFunc) {
	interfaces.Register(r, authMiddleware, m.controller)
}
