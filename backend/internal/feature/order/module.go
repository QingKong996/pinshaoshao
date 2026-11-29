package order

import (
	"context"

	cancelport "pinshaoshao/internal/coordination/cancellation/port"
	"pinshaoshao/internal/database"
	"pinshaoshao/internal/feature/cart/checkoutport"
	inventoryfeature "pinshaoshao/internal/feature/inventory"
	ordercontroller "pinshaoshao/internal/feature/order/controller"
	"pinshaoshao/internal/feature/order/paymentport"
	orderrepository "pinshaoshao/internal/feature/order/repository"
	orderservice "pinshaoshao/internal/feature/order/service"
	"pinshaoshao/internal/feature/order/shippingport"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
)

type CancellationService interface {
	Cancel(ctx context.Context, userID int, orderID int) error
}

type Module struct {
	controller        *ordercontroller.OrderController
	orderService      *orderservice.OrderService
	cancellationStore cancelport.OrderStore
	paymentLifecycle  paymentport.Lifecycle
	shippingLifecycle shippingport.Lifecycle
	canceller         ordercontroller.OrderCanceller
}

// NewModule wires the order feature and its stock reservation dependency.
func NewModule(
	pool *pgxpool.Pool,
	checkout checkoutport.Checkout,
	reservation inventoryfeature.Reservation,
) *Module {
	orderRepository := orderrepository.NewOrderRepository(pool)
	orderService := orderservice.NewOrderService(
		orderRepository,
		checkout,
		reservation,
		database.NewTransactor(pool),
	)
	return &Module{
		controller:        ordercontroller.NewOrderController(orderService),
		orderService:      orderService,
		cancellationStore: newCancellationOrderStore(orderRepository),
		paymentLifecycle:  orderService,
		shippingLifecycle: orderService,
	}
}

func (m *Module) SetCancellation(canceller CancellationService) {
	adapter := orderCancellationAdapter{service: canceller}
	m.canceller = adapter
	m.controller.SetCanceller(adapter)
}

func (m *Module) SetPaymentReconciler(reconciler orderservice.PaymentReconciler) {
	m.orderService.SetPaymentReconciler(reconciler)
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
	protected := r.Group("/api/v1")
	protected.Use(authMiddleware)
	protected.POST("/orders", m.controller.Create)
	protected.POST("/orders/direct", m.controller.CreateDirect)
	protected.GET("/orders", m.controller.List)
	protected.GET("/orders/:orderID", m.controller.Get)
	if m.canceller != nil {
		protected.POST("/orders/:orderID/cancel", m.controller.Cancel)
	}
}

// RegisterMerchant mounts the shop-scoped order routes on the engine.
func (m *Module) RegisterMerchant(r *gin.Engine, authMiddleware gin.HandlerFunc) {
	protected := r.Group("/api/v1/merchant")
	protected.Use(authMiddleware)
	protected.GET("/orders", m.controller.ListMerchant)
	protected.GET("/orders/:subOrderID", m.controller.GetMerchant)
	protected.GET("/orders/:subOrderID/receiver", m.controller.GetMerchantReceiver)
}
