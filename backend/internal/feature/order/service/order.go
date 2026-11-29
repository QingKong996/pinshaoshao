package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"pinshaoshao/internal/database"
	"pinshaoshao/internal/delivery"
	"pinshaoshao/internal/feature/cart/checkoutport"
	"pinshaoshao/internal/feature/inventory"
	"pinshaoshao/internal/feature/order/apperr"
	"pinshaoshao/internal/feature/order/model"
	"sort"
	"time"

	"github.com/google/uuid"
)

const (
	maxCheckoutItems     = 100
	defaultOrderPage     = 1
	defaultOrderPageSize = 10
	maxOrderPage         = 1_000_000
	maxOrderPageSize     = 100
)

type OrderRepository interface {
	ClaimCheckout(
		ctx context.Context,
		db database.DBTX,
		userID int,
		claim model.CheckoutClaim,
	) (model.CheckoutClaimResult, error)
	SaveCheckout(
		ctx context.Context,
		db database.DBTX,
		orderID int,
		draft model.CheckoutDraft,
	) error
	LockCatalogSKUs(
		ctx context.Context,
		db database.DBTX,
		skuIDs []int64,
	) (map[int]model.CatalogSKU, error)
	LockPaymentTarget(
		ctx context.Context,
		db database.DBTX,
		userID int,
		orderID int,
	) (*model.PaymentTarget, error)
	LockSettlementTarget(
		ctx context.Context,
		db database.DBTX,
		orderID int,
	) (*model.PaymentTarget, error)
	MarkPaid(ctx context.Context, db database.DBTX, orderID int, paidAt time.Time) error
	MarkSubOrdersAwaitingShipment(ctx context.Context, db database.DBTX, orderID int) error
	GetShippingTarget(
		ctx context.Context,
		shopID int,
		subOrderID int,
	) (*model.ShipmentTarget, error)
	LoadShippingTarget(
		ctx context.Context,
		db database.DBTX,
		shopID int,
		subOrderID int,
		forUpdate bool,
	) (*model.ShipmentTarget, error)
	LockOrder(ctx context.Context, db database.DBTX, orderID int) error
	MarkSubOrderShipped(
		ctx context.Context,
		db database.DBTX,
		subOrderID int,
		shippedAt time.Time,
	) error
	MarkSubOrderCompleted(
		ctx context.Context,
		db database.DBTX,
		subOrderID int,
		deliveredAt time.Time,
	) error
	LoadSubOrderStatusCounts(
		ctx context.Context,
		db database.DBTX,
		orderID int,
	) (model.SubOrderStatusCounts, error)
	SetOrderStatus(
		ctx context.Context,
		db database.DBTX,
		orderID int,
		status model.OrderStatus,
	) error
	List(ctx context.Context, userID int, filter model.OrderListFilter) (*model.OrderListResult, error)
	ListMerchant(ctx context.Context, shopID int, filter model.MerchantOrderListFilter) (*model.MerchantOrderListResult, error)
	GetMerchant(ctx context.Context, shopID int, subOrderID int) (*model.MerchantOrderDetail, error)
	GetMerchantReceiver(ctx context.Context, shopID int, subOrderID int) (*model.MerchantOrderReceiver, error)
	Get(ctx context.Context, userID int, orderID int) (*model.Order, error)
}

type CreateOrderInput struct {
	CheckoutKey     string
	Items           []model.CreateOrderItem
	ReceiverName    string
	ReceiverPhone   string
	ShippingAddress string
}

type CreateDirectOrderInput struct {
	CheckoutKey     string
	SKUID           int
	Quantity        int
	ReceiverName    string
	ReceiverPhone   string
	ShippingAddress string
}

type OrderService struct {
	orderRepository   OrderRepository
	checkout          checkoutport.Checkout
	reservation       inventory.Reservation
	transactor        Transactor
	paymentReconciler PaymentReconciler
}

type Transactor interface {
	WithinTx(ctx context.Context, fn func(context.Context, database.DBTX) error) error
}

type PaymentReconciler interface {
	ReconcileOrder(ctx context.Context, userID int, orderID int) (bool, error)
}

func NewOrderService(
	orderRepository OrderRepository,
	checkout checkoutport.Checkout,
	reservation inventory.Reservation,
	transactor Transactor,
) *OrderService {
	return &OrderService{
		orderRepository: orderRepository,
		checkout:        checkout,
		reservation:     reservation,
		transactor:      transactor,
	}
}

func (s *OrderService) SetPaymentReconciler(reconciler PaymentReconciler) {
	s.paymentReconciler = reconciler
}

func (s *OrderService) Create(ctx context.Context, userID int, input CreateOrderInput) (*model.Order, error) {
	normalized, requestHash, err := normalizeCreateOrderInput(input)
	if err != nil {
		return nil, fmt.Errorf("service.CreateOrder: %w", err)
	}

	var orderID int
	err = s.transactor.WithinTx(ctx, func(ctx context.Context, db database.DBTX) error {
		claim, err := s.orderRepository.ClaimCheckout(
			ctx,
			db,
			userID,
			model.CheckoutClaim{
				CheckoutKey:     normalized.CheckoutKey,
				RequestHash:     requestHash,
				ReceiverName:    normalized.ReceiverName,
				ReceiverPhone:   normalized.ReceiverPhone,
				ShippingAddress: normalized.ShippingAddress,
			},
		)
		if err != nil {
			return err
		}
		if claim.RequestHash != requestHash {
			return apperr.ErrCheckoutConflict
		}
		orderID = claim.OrderID
		if !claim.Created {
			return nil
		}

		return s.createCheckout(ctx, db, userID, orderID, normalized.Items)
	})
	if err != nil {
		return nil, fmt.Errorf("service.CreateOrder: %w", err)
	}
	order, err := s.orderRepository.Get(ctx, userID, orderID)
	if err != nil {
		return nil, fmt.Errorf("service.CreateOrder: %w", err)
	}
	return order, nil
}

func (s *OrderService) CreateDirect(ctx context.Context, userID int, input CreateDirectOrderInput) (*model.Order, error) {
	normalized, requestHash, err := normalizeCreateDirectOrderInput(input)
	if err != nil {
		return nil, fmt.Errorf("service.CreateDirectOrder: %w", err)
	}

	var orderID int
	err = s.transactor.WithinTx(ctx, func(ctx context.Context, db database.DBTX) error {
		claim, err := s.orderRepository.ClaimCheckout(
			ctx,
			db,
			userID,
			model.CheckoutClaim{
				CheckoutKey:     normalized.CheckoutKey,
				RequestHash:     requestHash,
				ReceiverName:    normalized.ReceiverName,
				ReceiverPhone:   normalized.ReceiverPhone,
				ShippingAddress: normalized.ShippingAddress,
			},
		)
		if err != nil {
			return err
		}
		if claim.RequestHash != requestHash {
			return apperr.ErrCheckoutConflict
		}
		orderID = claim.OrderID
		if !claim.Created {
			return nil
		}
		return s.createDirectCheckout(
			ctx,
			db,
			userID,
			orderID,
			normalized.SKUID,
			normalized.Quantity,
		)
	})
	if err != nil {
		return nil, fmt.Errorf("service.CreateDirectOrder: %w", err)
	}
	order, err := s.orderRepository.Get(ctx, userID, orderID)
	if err != nil {
		return nil, fmt.Errorf("service.CreateDirectOrder: %w", err)
	}
	return order, nil
}

func (s *OrderService) createCheckout(
	ctx context.Context,
	db database.DBTX,
	userID int,
	orderID int,
	items []model.CreateOrderItem,
) error {
	selections := make([]checkoutport.Selection, 0, len(items))
	for _, item := range items {
		selections = append(selections, checkoutport.Selection{
			CartItemID: item.CartItemID,
			Quantity:   item.Quantity,
		})
	}
	cartItems, err := s.checkout.ConsumeSelected(ctx, db, userID, selections)
	if err != nil {
		if errors.Is(err, checkoutport.ErrItemsChanged) {
			return apperr.ErrCartItemsChanged
		}
		return err
	}

	skuIDs := make([]int64, 0, len(cartItems))
	for _, item := range cartItems {
		skuIDs = append(skuIDs, int64(item.SKUID))
	}
	catalog, err := s.orderRepository.LockCatalogSKUs(ctx, db, skuIDs)
	if err != nil {
		return err
	}

	checkoutItems := make([]model.CheckoutItem, 0, len(cartItems))
	reservations := make(map[int]int, len(cartItems))
	for _, item := range cartItems {
		sku, ok := catalog[item.SKUID]
		if !ok || !sku.Available() {
			return apperr.ErrProductUnavailable
		}
		checkoutItems = append(checkoutItems, model.CheckoutItem{
			ProductID:      item.ProductID,
			SKUID:          item.SKUID,
			ProductName:    item.ProductName,
			Specs:          item.Specs,
			UnitPriceCents: item.UnitPriceCents,
			Quantity:       item.Quantity,
			ShopID:         sku.ShopID,
			ShopName:       sku.ShopName,
		})
		reservations[item.SKUID] += item.Quantity
	}
	if err := s.freeze(ctx, db, reservations); err != nil {
		return err
	}
	draft, err := model.NewCheckoutDraft(checkoutItems, time.Now())
	if err != nil {
		return err
	}
	return s.orderRepository.SaveCheckout(ctx, db, orderID, draft)
}

func (s *OrderService) createDirectCheckout(
	ctx context.Context,
	db database.DBTX,
	userID int,
	orderID int,
	skuID int,
	quantity int,
) error {
	catalog, err := s.orderRepository.LockCatalogSKUs(ctx, db, []int64{int64(skuID)})
	if err != nil {
		return err
	}
	sku, ok := catalog[skuID]
	if !ok || !sku.Available() {
		return apperr.ErrProductUnavailable
	}
	if err := s.freeze(ctx, db, map[int]int{skuID: quantity}); err != nil {
		return err
	}

	draft, err := model.NewCheckoutDraft([]model.CheckoutItem{{
		ProductID:      sku.ProductID,
		SKUID:          sku.SKUID,
		ProductName:    sku.ProductName,
		Specs:          sku.Specs,
		UnitPriceCents: sku.PriceCents,
		Quantity:       quantity,
		ShopID:         sku.ShopID,
		ShopName:       sku.ShopName,
	}}, time.Now())
	if err != nil {
		return err
	}
	return s.orderRepository.SaveCheckout(ctx, db, orderID, draft)
}

func (s *OrderService) freeze(
	ctx context.Context,
	db database.DBTX,
	quantities map[int]int,
) error {
	items := make([]inventory.ReservationItem, 0, len(quantities))
	for skuID, quantity := range quantities {
		items = append(items, inventory.ReservationItem{
			SKUID:    skuID,
			Quantity: quantity,
		})
	}
	sort.Slice(items, func(i, j int) bool {
		return items[i].SKUID < items[j].SKUID
	})
	if err := s.reservation.Freeze(ctx, db, items); err != nil {
		switch {
		case errors.Is(err, inventory.ErrInsufficientStock):
			return apperr.ErrInsufficientStock
		case errors.Is(err, inventory.ErrInventoryItemNotFound):
			return apperr.ErrProductUnavailable
		default:
			return err
		}
	}
	return nil
}

func (s *OrderService) List(ctx context.Context, userID int, filter model.OrderListFilter) (*model.OrderListResult, error) {
	normalized, err := normalizeOrderListFilter(filter)
	if err != nil {
		return nil, fmt.Errorf("service.ListOrders: %w", err)
	}

	orders, err := s.orderRepository.List(ctx, userID, normalized)
	if err != nil {
		return nil, fmt.Errorf("service.ListOrders: %w", err)
	}
	return orders, nil
}

func (s *OrderService) Get(ctx context.Context, userID int, orderID int) (*model.Order, error) {
	if orderID <= 0 {
		return nil, fmt.Errorf("service.GetOrder: %w", apperr.ErrInvalidOrderID)
	}

	order, err := s.orderRepository.Get(ctx, userID, orderID)
	if err != nil {
		return nil, fmt.Errorf("service.GetOrder: %w", err)
	}
	if order.Status != model.OrderStatusPendingPayment || s.paymentReconciler == nil {
		return order, nil
	}
	changed, err := s.paymentReconciler.ReconcileOrder(ctx, userID, orderID)
	if err != nil {
		slog.WarnContext(ctx, "reconcile order payment", "order_id", orderID, "error", err)
		return order, nil
	}
	if !changed {
		return order, nil
	}
	reloaded, err := s.orderRepository.Get(ctx, userID, orderID)
	if err != nil {
		return nil, fmt.Errorf("service.GetOrder: %w", err)
	}
	return reloaded, nil
}

func normalizeOrderListFilter(filter model.OrderListFilter) (model.OrderListFilter, error) {
	if filter.Page == 0 {
		filter.Page = defaultOrderPage
	}
	if filter.PageSize == 0 {
		filter.PageSize = defaultOrderPageSize
	}
	if filter.Page < 1 ||
		filter.Page > maxOrderPage ||
		filter.PageSize < 1 ||
		filter.PageSize > maxOrderPageSize {
		return model.OrderListFilter{}, apperr.ErrInvalidOrderList
	}
	return filter, nil
}

func normalizeCreateOrderInput(input CreateOrderInput) (CreateOrderInput, string, error) {
	checkoutKey, err := uuid.Parse(input.CheckoutKey)
	if err != nil || checkoutKey == uuid.Nil {
		return CreateOrderInput{}, "", apperr.ErrInvalidCheckout
	}
	if len(input.Items) == 0 || len(input.Items) > maxCheckoutItems {
		return CreateOrderInput{}, "", apperr.ErrInvalidCheckout
	}

	seen := make(map[int]struct{}, len(input.Items))
	items := make([]model.CreateOrderItem, 0, len(input.Items))
	for _, item := range input.Items {
		if item.CartItemID <= 0 || item.Quantity <= 0 {
			return CreateOrderInput{}, "", apperr.ErrInvalidCheckout
		}
		if _, exists := seen[item.CartItemID]; exists {
			return CreateOrderInput{}, "", apperr.ErrInvalidCheckout
		}
		seen[item.CartItemID] = struct{}{}
		items = append(items, item)
	}
	sort.Slice(items, func(i, j int) bool {
		return items[i].CartItemID < items[j].CartItemID
	})

	delivery, err := normalizeDelivery(
		input.ReceiverName,
		input.ReceiverPhone,
		input.ShippingAddress,
	)
	if err != nil {
		return CreateOrderInput{}, "", err
	}

	normalized := CreateOrderInput{
		CheckoutKey:     checkoutKey.String(),
		Items:           items,
		ReceiverName:    delivery.ReceiverName,
		ReceiverPhone:   delivery.ReceiverPhone,
		ShippingAddress: delivery.ShippingAddress,
	}
	hash, err := requestHash(normalized)
	if err != nil {
		return CreateOrderInput{}, "", err
	}
	return normalized, hash, nil
}

func normalizeCreateDirectOrderInput(input CreateDirectOrderInput) (CreateDirectOrderInput, string, error) {
	checkoutKey, err := uuid.Parse(input.CheckoutKey)
	if err != nil || checkoutKey == uuid.Nil {
		return CreateDirectOrderInput{}, "", apperr.ErrInvalidCheckout
	}
	if input.SKUID <= 0 || input.Quantity <= 0 || input.Quantity > math.MaxInt32 {
		return CreateDirectOrderInput{}, "", apperr.ErrInvalidCheckout
	}

	delivery, err := normalizeDelivery(
		input.ReceiverName,
		input.ReceiverPhone,
		input.ShippingAddress,
	)
	if err != nil {
		return CreateDirectOrderInput{}, "", err
	}

	normalized := CreateDirectOrderInput{
		CheckoutKey:     checkoutKey.String(),
		SKUID:           input.SKUID,
		Quantity:        input.Quantity,
		ReceiverName:    delivery.ReceiverName,
		ReceiverPhone:   delivery.ReceiverPhone,
		ShippingAddress: delivery.ShippingAddress,
	}
	hash, err := directRequestHash(normalized)
	if err != nil {
		return CreateDirectOrderInput{}, "", err
	}
	return normalized, hash, nil
}

func normalizeDelivery(receiverName, receiverPhone, shippingAddress string) (delivery.Info, error) {
	info, err := delivery.New(receiverName, receiverPhone, shippingAddress)
	if err != nil {
		return delivery.Info{}, apperr.ErrInvalidCheckout
	}
	return info, nil
}

func requestHash(input CreateOrderInput) (string, error) {
	payload := struct {
		Items           []model.CreateOrderItem
		ReceiverName    string
		ReceiverPhone   string
		ShippingAddress string
	}{
		Items:           input.Items,
		ReceiverName:    input.ReceiverName,
		ReceiverPhone:   input.ReceiverPhone,
		ShippingAddress: input.ShippingAddress,
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("hash checkout request: %w", err)
	}
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:]), nil
}

func directRequestHash(input CreateDirectOrderInput) (string, error) {
	payload := struct {
		SKUID           int
		Quantity        int
		ReceiverName    string
		ReceiverPhone   string
		ShippingAddress string
	}{
		SKUID:           input.SKUID,
		Quantity:        input.Quantity,
		ReceiverName:    input.ReceiverName,
		ReceiverPhone:   input.ReceiverPhone,
		ShippingAddress: input.ShippingAddress,
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("hash direct checkout request: %w", err)
	}
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:]), nil
}
