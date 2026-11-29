package model

import (
	"math"
	"sort"
	"time"

	"pinshaoshao/internal/feature/order/apperr"
)

const PendingPaymentTTL = 30 * time.Minute

type OrderStatus string

const (
	OrderStatusPendingPayment   OrderStatus = "pending_payment"
	OrderStatusPaid             OrderStatus = "paid"
	OrderStatusPartiallyShipped OrderStatus = "partially_shipped"
	OrderStatusShipped          OrderStatus = "shipped"
	OrderStatusCompleted        OrderStatus = "completed"
	OrderStatusCancelled        OrderStatus = "cancelled"
)

type SubOrderStatus string

const (
	SubOrderStatusPendingPayment   SubOrderStatus = "pending_payment"
	SubOrderStatusAwaitingShipment SubOrderStatus = "awaiting_shipment"
	SubOrderStatusShipped          SubOrderStatus = "shipped"
	SubOrderStatusCompleted        SubOrderStatus = "completed"
	SubOrderStatusCancelled        SubOrderStatus = "cancelled"
)

type Order struct {
	ID               int
	UserID           int
	CheckoutKey      string
	Status           OrderStatus
	TotalAmountCents int64
	ReceiverName     string
	ReceiverPhone    string
	ShippingAddress  string
	PaidAt           *time.Time
	CreatedAt        time.Time
	UpdatedAt        time.Time
	SubOrders        []SubOrder
}

func (o Order) ExpiresAt() time.Time {
	return o.CreatedAt.Add(PendingPaymentTTL)
}

type SubOrder struct {
	ID               int
	OrderID          int
	ShopID           int
	ShopName         string
	Status           SubOrderStatus
	TotalAmountCents int64
	CreatedAt        time.Time
	UpdatedAt        time.Time
	Items            []OrderItem
}

type OrderItem struct {
	ID              int
	SubOrderID      int
	ProductID       int
	SKUID           int
	ProductName     string
	Specs           map[string]string
	UnitPriceCents  int64
	Quantity        int
	LineAmountCents int64
}

type OrderSummary struct {
	ID               int
	Status           OrderStatus
	TotalAmountCents int64
	ItemCount        int64
	ShopCount        int
	CreatedAt        time.Time
}

func (s OrderSummary) ExpiresAt() time.Time {
	return s.CreatedAt.Add(PendingPaymentTTL)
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
	Status   SubOrderStatus
	Page     int
	PageSize int
}

type MerchantOrderSummary struct {
	ID               int
	OrderID          int
	Status           SubOrderStatus
	TotalAmountCents int64
	ItemCount        int64
	PaidAt           *time.Time
	CreatedAt        time.Time
}

type MerchantOrderDetail struct {
	ID               int
	OrderID          int
	Status           SubOrderStatus
	TotalAmountCents int64
	ItemCount        int64
	PaidAt           *time.Time
	CreatedAt        time.Time
	UpdatedAt        time.Time
	Items            []OrderItem
}

type MerchantOrderReceiver struct {
	Status          SubOrderStatus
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

type CreateOrderInput struct {
	CheckoutKey     string
	RequestHash     string
	Items           []CreateOrderItem
	ReceiverName    string
	ReceiverPhone   string
	ShippingAddress string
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

type CreateDirectOrderInput struct {
	CheckoutKey     string
	RequestHash     string
	SKUID           int
	Quantity        int
	ReceiverName    string
	ReceiverPhone   string
	ShippingAddress string
}

type ReservationItem struct {
	SKUID    int
	Quantity int
}

type CatalogSKU struct {
	SKUID       int
	ProductID   int
	ProductName string
	Specs       map[string]string
	PriceCents  int64
	ShopID      int
	ShopName    string
	ShopStatus  string
	Status      string
	Enabled     bool
}

func (s CatalogSKU) Available() bool {
	return s.Status == "on_shelf" && s.ShopStatus == "active" && s.Enabled
}

type CheckoutItem struct {
	ProductID      int
	SKUID          int
	ProductName    string
	Specs          map[string]string
	UnitPriceCents int64
	Quantity       int
	ShopID         int
	ShopName       string
}

type CheckoutLine struct {
	ProductID       int
	SKUID           int
	ProductName     string
	Specs           map[string]string
	UnitPriceCents  int64
	Quantity        int
	LineAmountCents int64
}

type CheckoutSubOrder struct {
	ShopID           int
	ShopName         string
	Status           SubOrderStatus
	TotalAmountCents int64
	Items            []CheckoutLine
}

type CheckoutDraft struct {
	Status           OrderStatus
	TotalAmountCents int64
	PaidAt           *time.Time
	SubOrders        []CheckoutSubOrder
}

func NewCheckoutDraft(items []CheckoutItem, now time.Time) (CheckoutDraft, error) {
	if len(items) == 0 {
		return CheckoutDraft{}, apperr.ErrInvalidCheckout
	}

	groups := make(map[int]*CheckoutSubOrder, len(items))
	seen := make(map[int]struct{}, len(items))
	for _, item := range items {
		if item.ShopID <= 0 ||
			item.ProductID <= 0 ||
			item.SKUID <= 0 ||
			item.Quantity <= 0 {
			return CheckoutDraft{}, apperr.ErrInvalidCheckout
		}
		if _, exists := seen[item.SKUID]; exists {
			return CheckoutDraft{}, apperr.ErrInvalidCheckout
		}
		seen[item.SKUID] = struct{}{}

		lineAmount, err := safeLineAmount(item.UnitPriceCents, item.Quantity)
		if err != nil {
			return CheckoutDraft{}, err
		}
		group, exists := groups[item.ShopID]
		if !exists {
			group = &CheckoutSubOrder{
				ShopID:   item.ShopID,
				ShopName: item.ShopName,
				Items:    make([]CheckoutLine, 0),
			}
			groups[item.ShopID] = group
		}
		group.TotalAmountCents, err = safeAddAmount(group.TotalAmountCents, lineAmount)
		if err != nil {
			return CheckoutDraft{}, err
		}
		group.Items = append(group.Items, CheckoutLine{
			ProductID:       item.ProductID,
			SKUID:           item.SKUID,
			ProductName:     item.ProductName,
			Specs:           item.Specs,
			UnitPriceCents:  item.UnitPriceCents,
			Quantity:        item.Quantity,
			LineAmountCents: lineAmount,
		})
	}

	shopIDs := make([]int, 0, len(groups))
	var totalAmount int64
	for shopID, group := range groups {
		shopIDs = append(shopIDs, shopID)
		nextTotal, err := safeAddAmount(totalAmount, group.TotalAmountCents)
		if err != nil {
			return CheckoutDraft{}, err
		}
		totalAmount = nextTotal
	}
	sort.Ints(shopIDs)

	draft := CheckoutDraft{
		Status:           OrderStatusPendingPayment,
		TotalAmountCents: totalAmount,
		SubOrders:        make([]CheckoutSubOrder, 0, len(shopIDs)),
	}
	for _, shopID := range shopIDs {
		group := groups[shopID]
		sort.Slice(group.Items, func(i, j int) bool {
			return group.Items[i].SKUID < group.Items[j].SKUID
		})
		group.Status = SubOrderStatusPendingPayment
		draft.SubOrders = append(draft.SubOrders, *group)
	}
	if totalAmount == 0 {
		paidAt := now.UTC()
		draft.Status = OrderStatusPaid
		draft.PaidAt = &paidAt
		for index := range draft.SubOrders {
			draft.SubOrders[index].Status = SubOrderStatusAwaitingShipment
		}
	}
	return draft, nil
}

func safeLineAmount(unitPriceCents int64, quantity int) (int64, error) {
	if unitPriceCents < 0 || quantity <= 0 ||
		unitPriceCents > math.MaxInt64/int64(quantity) {
		return 0, apperr.ErrOrderAmountInvalid
	}
	return unitPriceCents * int64(quantity), nil
}

func safeAddAmount(total int64, amount int64) (int64, error) {
	if amount < 0 || total > math.MaxInt64-amount {
		return 0, apperr.ErrOrderAmountInvalid
	}
	return total + amount, nil
}

type CancelTarget struct {
	OrderID int
	UserID  int
	Status  OrderStatus
	Items   []ReservationItem
}

type PaymentTarget struct {
	OrderID          int
	UserID           int
	Status           OrderStatus
	TotalAmountCents int64
	CreatedAt        time.Time
}

func (t PaymentTarget) ExpiresAt() time.Time {
	return t.CreatedAt.Add(PendingPaymentTTL)
}

func (t PaymentTarget) Expired(at time.Time) bool {
	return at.After(t.ExpiresAt())
}

type ShipmentTarget struct {
	SubOrderID      int
	OrderID         int
	UserID          int
	ShopID          int
	ShopName        string
	Status          SubOrderStatus
	Items           []ShipmentItem
	ReceiverName    string
	ReceiverPhone   string
	ShippingAddress string
}

type ShipmentItem struct {
	SKUID       int
	ProductName string
	Quantity    int
}

type SubOrderStatusCounts struct {
	Total     int
	Pending   int
	Awaiting  int
	Shipped   int
	Completed int
	Cancelled int
}

func (c SubOrderStatusCounts) OrderStatus() (OrderStatus, error) {
	if c.Total == 0 {
		return "", apperr.ErrOrderStateInvalid
	}
	switch {
	case c.Completed == c.Total:
		return OrderStatusCompleted, nil
	case c.Shipped+c.Completed == c.Total:
		return OrderStatusShipped, nil
	case c.Shipped+c.Completed > 0:
		return OrderStatusPartiallyShipped, nil
	case c.Awaiting == c.Total:
		return OrderStatusPaid, nil
	case c.Cancelled == c.Total:
		return OrderStatusCancelled, nil
	case c.Pending == c.Total:
		return OrderStatusPendingPayment, nil
	default:
		return "", apperr.ErrOrderStateInvalid
	}
}
