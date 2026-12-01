package application

import (
	"time"

	"pinshaoshao/internal/feature/order/domain"
)

type OrderSummary struct {
	ID               int
	Status           domain.OrderStatus
	TotalAmountCents int64
	ItemCount        int64
	ShopCount        int
	CreatedAt        time.Time
}

func (s OrderSummary) ExpiresAt() time.Time {
	return s.CreatedAt.Add(domain.PendingPaymentTTL)
}

type OrderListFilter struct {
	Page     int
	PageSize int
}

type OrderListResult struct {
	Orders   []OrderSummary
	Page     int
	PageSize int
	Total    int64
}

type MerchantOrderListFilter struct {
	Status   domain.SubOrderStatus
	Page     int
	PageSize int
}

type MerchantOrderSummary struct {
	ID               int
	OrderID          int
	Status           domain.SubOrderStatus
	TotalAmountCents int64
	ItemCount        int64
	PaidAt           *time.Time
	CreatedAt        time.Time
}

type MerchantOrderDetail struct {
	ID               int
	OrderID          int
	Status           domain.SubOrderStatus
	TotalAmountCents int64
	ItemCount        int64
	PaidAt           *time.Time
	CreatedAt        time.Time
	UpdatedAt        time.Time
	Items            []domain.OrderItem
}

type MerchantOrderReceiver struct {
	Status          domain.SubOrderStatus
	ReceiverName    string
	ReceiverPhone   string
	ShippingAddress string
}

type MerchantOrderListResult struct {
	Orders   []MerchantOrderSummary
	Page     int
	PageSize int
	Total    int64
}

type CreateOrderItem struct {
	CartItemID int
	Quantity   int
}

type CheckoutClaim struct {
	CheckoutKey     string
	RequestHash     string
	ReceiverName    string
	ReceiverPhone   string
	ShippingAddress string
}

type CheckoutClaimResult struct {
	OrderID     int
	RequestHash string
	Created     bool
}

type ShipmentTarget struct {
	domain.SubOrder
	UserID          int
	ReceiverName    string
	ReceiverPhone   string
	ShippingAddress string
}
