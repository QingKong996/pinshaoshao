package domain

import (
	"math"
	"sort"
	"time"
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

func (o Order) Expired(at time.Time) bool {
	return at.After(o.ExpiresAt())
}

func (o *Order) SettlePayment(paidAt time.Time) (bool, error) {
	if o.Status != OrderStatusPendingPayment {
		return false, nil
	}
	if o.Expired(paidAt) {
		return false, ErrOrderExpired
	}
	o.markPaid(paidAt)
	return true, nil
}

func (o *Order) Cancel() (bool, error) {
	switch o.Status {
	case OrderStatusCancelled:
		return false, nil
	case OrderStatusPendingPayment:
		o.Status = OrderStatusCancelled
		for index := range o.SubOrders {
			if o.SubOrders[index].Status == SubOrderStatusPendingPayment {
				o.SubOrders[index].Status = SubOrderStatusCancelled
			}
		}
		return true, nil
	default:
		return false, ErrOrderCannotCancel
	}
}

func (o *Order) markPaid(at time.Time) {
	paidAt := at.UTC()
	o.Status = OrderStatusPaid
	o.PaidAt = &paidAt
	for index := range o.SubOrders {
		if o.SubOrders[index].Status == SubOrderStatusPendingPayment {
			o.SubOrders[index].Status = SubOrderStatusAwaitingShipment
		}
	}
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

func (s *SubOrder) Ship() (bool, error) {
	switch s.Status {
	case SubOrderStatusShipped, SubOrderStatusCompleted:
		return false, nil
	case SubOrderStatusAwaitingShipment:
		if len(s.Items) == 0 {
			return false, ErrOrderStateInvalid
		}
		s.Status = SubOrderStatusShipped
		return true, nil
	default:
		return false, ErrSubOrderNotShippable
	}
}

func (s *SubOrder) Complete() (bool, error) {
	switch s.Status {
	case SubOrderStatusCompleted:
		return false, nil
	case SubOrderStatusShipped:
		s.Status = SubOrderStatusCompleted
		return true, nil
	default:
		return false, ErrSubOrderNotShippable
	}
}

func (s SubOrderStatus) AllowsReceiverDisclosure() bool {
	switch s {
	case SubOrderStatusAwaitingShipment, SubOrderStatusShipped, SubOrderStatusCompleted:
		return true
	default:
		return false
	}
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

func NewOrder(items []CheckoutItem, now time.Time) (Order, error) {
	if len(items) == 0 {
		return Order{}, ErrInvalidCheckout
	}

	groups := make(map[int]*SubOrder, len(items))
	seen := make(map[int]struct{}, len(items))
	for _, item := range items {
		if item.ShopID <= 0 ||
			item.ProductID <= 0 ||
			item.SKUID <= 0 ||
			item.Quantity <= 0 {
			return Order{}, ErrInvalidCheckout
		}
		if _, exists := seen[item.SKUID]; exists {
			return Order{}, ErrInvalidCheckout
		}
		seen[item.SKUID] = struct{}{}

		lineAmount, err := safeLineAmount(item.UnitPriceCents, item.Quantity)
		if err != nil {
			return Order{}, err
		}
		group, exists := groups[item.ShopID]
		if !exists {
			group = &SubOrder{
				ShopID:   item.ShopID,
				ShopName: item.ShopName,
				Status:   SubOrderStatusPendingPayment,
			}
			groups[item.ShopID] = group
		}
		group.TotalAmountCents, err = safeAddAmount(group.TotalAmountCents, lineAmount)
		if err != nil {
			return Order{}, err
		}
		group.Items = append(group.Items, OrderItem{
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
			return Order{}, err
		}
		totalAmount = nextTotal
	}
	sort.Ints(shopIDs)

	order := Order{
		Status:           OrderStatusPendingPayment,
		TotalAmountCents: totalAmount,
		CreatedAt:        now.UTC(),
		SubOrders:        make([]SubOrder, 0, len(shopIDs)),
	}
	for _, shopID := range shopIDs {
		group := groups[shopID]
		sort.Slice(group.Items, func(i, j int) bool {
			return group.Items[i].SKUID < group.Items[j].SKUID
		})
		order.SubOrders = append(order.SubOrders, *group)
	}
	if totalAmount == 0 {
		order.markPaid(now)
	}
	return order, nil
}

func safeLineAmount(unitPriceCents int64, quantity int) (int64, error) {
	if unitPriceCents < 0 || quantity <= 0 ||
		unitPriceCents > math.MaxInt64/int64(quantity) {
		return 0, ErrOrderAmountInvalid
	}
	return unitPriceCents * int64(quantity), nil
}

func safeAddAmount(total int64, amount int64) (int64, error) {
	if amount < 0 || total > math.MaxInt64-amount {
		return 0, ErrOrderAmountInvalid
	}
	return total + amount, nil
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
		return "", ErrOrderStateInvalid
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
		return "", ErrOrderStateInvalid
	}
}
