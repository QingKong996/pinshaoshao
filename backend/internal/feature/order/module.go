package order

import (
	cancelport "pinshaoshao/internal/coordination/cancellation/port"
	"pinshaoshao/internal/database"
	"pinshaoshao/internal/feature/cart/application/checkoutport"
	"pinshaoshao/internal/feature/inventory/application/stockport"
	"pinshaoshao/internal/feature/order/application"
	"pinshaoshao/internal/feature/order/application/paymentport"
	"pinshaoshao/internal/feature/order/application/shippingport"
	"pinshaoshao/internal/feature/order/infrastructure"
	"pinshaoshao/internal/feature/order/interface"
	"pinshaoshao/internal/feature/product/application/catalogport"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Module struct {
	controller        *interfaces.OrderController
	orderService      *application.OrderService
	cancellationStore cancelport.OrderStore
	paymentLifecycle  paymentport.Lifecycle
	shippingLifecycle shippingport.Lifecycle
	canceller         bool
}

// NewModule wires the order feature and its stock reservation dependency.
func NewModule(
	pool *pgxpool.Pool,
	checkout checkoutport.Checkout,
	catalog catalogport.Catalog,
	reservation stockport.Reservation,
) *Module {
	orderRepository := infrastructure.NewOrderRepository(pool)
	orderService := application.NewOrderService(
		orderRepository,
		checkout,
		catalog,
		reservation,
		database.NewTransactor(pool),
	)
	return &Module{
		controller:        interfaces.NewOrderController(orderService),
		orderService:      orderService,
		cancellationStore: application.NewCancellationOrderStore(orderRepository),
		paymentLifecycle:  orderService,
		shippingLifecycle: orderService,
	}
}

func (m *Module) SetCancellation(canceller interfaces.OrderCanceller) {
	m.controller.SetCanceller(interfaces.AdaptCancellation(canceller))
	m.canceller = true
}

// CancellationOrderPort returns the order operations needed by cancellation.
func (m *Module) CancellationOrderPort() cancelport.OrderStore {
	return m.cancellationStore
}

// PaymentLifecycle returns the order state operations used by the payment feature.
func (m *Module) PaymentLifecycle() paymentport.Lifecycle {
	return m.paymentLifecycle
}

// ShippingLifecycle returns the order state operations used by the logistics feature.
func (m *Module) ShippingLifecycle() shippingport.Lifecycle {
	return m.shippingLifecycle
}

// Register mounts the buyer order routes on the engine.
func (m *Module) Register(r *gin.Engine, authMiddleware gin.HandlerFunc) {
	interfaces.Register(r, authMiddleware, m.controller, m.canceller)
}

// RegisterMerchant mounts the shop-scoped order routes on the engine.
func (m *Module) RegisterMerchant(r *gin.Engine, authMiddleware gin.HandlerFunc) {
	interfaces.RegisterMerchant(r, authMiddleware, m.controller)
}
