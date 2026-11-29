package service_test

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"pinshaoshao/internal/database"
	"pinshaoshao/internal/feature/cart/checkoutport"
	inventoryapperr "pinshaoshao/internal/feature/inventory/apperr"
	inventorymodel "pinshaoshao/internal/feature/inventory/model"
	"pinshaoshao/internal/feature/order/apperr"
	"pinshaoshao/internal/feature/order/mocks"
	"pinshaoshao/internal/feature/order/model"
	"pinshaoshao/internal/feature/order/paymentport"
	"pinshaoshao/internal/feature/order/service"

	"go.uber.org/mock/gomock"
)

const testCheckoutKey = "4f2614df-f674-4b5e-a9e4-3fc5e7f62013"

func newTestService(t *testing.T) (*service.OrderService, *mocks.MockOrderRepository) {
	t.Helper()

	orderService, repository, _, _ := newTestServiceWithCheckout(t)
	return orderService, repository
}

func newTestServiceWithCheckout(
	t *testing.T,
) (
	*service.OrderService,
	*mocks.MockOrderRepository,
	*fakeCheckout,
	*fakeReservation,
) {
	t.Helper()

	repository := mocks.NewMockOrderRepository(gomock.NewController(t))
	checkout := &fakeCheckout{}
	reservation := &fakeReservation{}
	return service.NewOrderService(
		repository,
		checkout,
		reservation,
		noopTransactor{},
	), repository, checkout, reservation
}

type noopTransactor struct{}

func (noopTransactor) WithinTx(
	ctx context.Context,
	fn func(context.Context, database.DBTX) error,
) error {
	return fn(ctx, nil)
}

type fakeCheckout struct {
	consume func(context.Context, database.DBTX, int, []checkoutport.Selection) ([]checkoutport.Item, error)
	calls   int
}

func (f *fakeCheckout) ConsumeSelected(
	ctx context.Context,
	db database.DBTX,
	userID int,
	selections []checkoutport.Selection,
) ([]checkoutport.Item, error) {
	f.calls++
	if f.consume == nil {
		return nil, nil
	}
	return f.consume(ctx, db, userID, selections)
}

type fakeReservation struct {
	freezeErr error
	commitErr error
	frozen    [][]inventorymodel.ReservationItem
	committed [][]inventorymodel.ReservationItem
}

func (f *fakeReservation) Freeze(
	_ context.Context,
	_ database.DBTX,
	items []inventorymodel.ReservationItem,
) error {
	f.frozen = append(f.frozen, items)
	return f.freezeErr
}

func (f *fakeReservation) Release(
	context.Context,
	database.DBTX,
	[]inventorymodel.ReservationItem,
) error {
	return nil
}

func (f *fakeReservation) Commit(
	_ context.Context,
	_ database.DBTX,
	items []inventorymodel.ReservationItem,
) error {
	f.committed = append(f.committed, items)
	return f.commitErr
}

type fakePaymentReconciler struct {
	changed bool
	err     error
	calls   int
}

func (f *fakePaymentReconciler) ReconcileOrder(
	context.Context,
	int,
	int,
) (bool, error) {
	f.calls++
	return f.changed, f.err
}

func TestOrderServiceCreateFromCart(t *testing.T) {
	ctx := context.Background()
	orderService, repository, checkout, reservation := newTestServiceWithCheckout(t)
	order := &model.Order{ID: 42}

	checkout.consume = func(
		_ context.Context,
		_ database.DBTX,
		userID int,
		selections []checkoutport.Selection,
	) ([]checkoutport.Item, error) {
		if userID != 7 {
			t.Fatalf("user ID = %d, want 7", userID)
		}
		if len(selections) != 2 ||
			selections[0].CartItemID != 1 ||
			selections[1].CartItemID != 2 {
			t.Fatalf("selections = %+v, want sorted cart item IDs", selections)
		}
		return []checkoutport.Item{
			{
				ID:             1,
				ProductID:      10,
				SKUID:          5,
				ProductName:    "T-shirt",
				Specs:          map[string]string{"color": "black"},
				UnitPriceCents: 1999,
				Quantity:       2,
			},
			{
				ID:             2,
				ProductID:      11,
				SKUID:          6,
				ProductName:    "Socks",
				UnitPriceCents: 2999,
				Quantity:       1,
			},
		}, nil
	}

	repository.EXPECT().
		ClaimCheckout(ctx, nil, 7, gomock.Any()).
		DoAndReturn(func(
			_ context.Context,
			_ database.DBTX,
			_ int,
			claim model.CheckoutClaim,
		) (model.CheckoutClaimResult, error) {
			if claim.CheckoutKey != testCheckoutKey {
				t.Fatalf("checkout key = %q, want %q", claim.CheckoutKey, testCheckoutKey)
			}
			if len(claim.RequestHash) != 64 {
				t.Fatalf("request hash length = %d, want 64", len(claim.RequestHash))
			}
			if claim.ReceiverName != "Alice" ||
				claim.ReceiverPhone != "+8613800138000" ||
				claim.ShippingAddress != "Shanghai" {
				t.Fatalf("receiver = %+v, want trimmed values", claim)
			}
			return model.CheckoutClaimResult{
				OrderID:     42,
				RequestHash: claim.RequestHash,
				Created:     true,
			}, nil
		})
	repository.EXPECT().
		LockCatalogSKUs(ctx, nil, []int64{5, 6}).
		Return(map[int]model.CatalogSKU{
			5: {
				SKUID:       5,
				ProductID:   10,
				ProductName: "T-shirt",
				Specs:       map[string]string{"color": "black"},
				PriceCents:  1999,
				ShopID:      3,
				ShopName:    "Example shop",
				ShopStatus:  "active",
				Status:      "on_shelf",
				Enabled:     true,
			},
			6: {
				SKUID:       6,
				ProductID:   11,
				ProductName: "Socks",
				PriceCents:  2999,
				ShopID:      3,
				ShopName:    "Example shop",
				ShopStatus:  "active",
				Status:      "on_shelf",
				Enabled:     true,
			},
		}, nil)
	repository.EXPECT().
		SaveCheckout(ctx, nil, 42, gomock.Any()).
		DoAndReturn(func(
			_ context.Context,
			_ database.DBTX,
			_ int,
			draft model.CheckoutDraft,
		) error {
			if draft.Status != model.OrderStatusPendingPayment ||
				draft.TotalAmountCents != 6997 ||
				len(draft.SubOrders) != 1 ||
				len(draft.SubOrders[0].Items) != 2 {
				t.Fatalf("draft = %+v", draft)
			}
			return nil
		})
	repository.EXPECT().Get(ctx, 7, 42).Return(order, nil)

	got, err := orderService.Create(ctx, 7, service.CreateOrderInput{
		CheckoutKey: strings.ToUpper(testCheckoutKey),
		Items: []model.CreateOrderItem{
			{CartItemID: 2, Quantity: 1},
			{CartItemID: 1, Quantity: 2},
		},
		ReceiverName:    "  Alice  ",
		ReceiverPhone:   "  +8613800138000 ",
		ShippingAddress: "  Shanghai ",
	})
	if err != nil {
		t.Fatalf("create order: %v", err)
	}
	if got != order {
		t.Fatalf("order = %p, want %p", got, order)
	}
	if len(reservation.frozen) != 1 ||
		len(reservation.frozen[0]) != 2 ||
		reservation.frozen[0][0].SKUID != 5 ||
		reservation.frozen[0][1].SKUID != 6 {
		t.Fatalf("frozen reservations = %+v", reservation.frozen)
	}
}

func TestOrderServiceCreateIsIdempotentByCheckoutKey(t *testing.T) {
	ctx := context.Background()
	orderService, repository, checkout, _ := newTestServiceWithCheckout(t)
	order := &model.Order{ID: 42}

	repository.EXPECT().
		ClaimCheckout(ctx, nil, 7, gomock.Any()).
		DoAndReturn(func(
			_ context.Context,
			_ database.DBTX,
			_ int,
			claim model.CheckoutClaim,
		) (model.CheckoutClaimResult, error) {
			return model.CheckoutClaimResult{
				OrderID:     42,
				RequestHash: claim.RequestHash,
			}, nil
		})
	repository.EXPECT().Get(ctx, 7, 42).Return(order, nil)

	got, err := orderService.Create(ctx, 7, service.CreateOrderInput{
		CheckoutKey:     testCheckoutKey,
		Items:           []model.CreateOrderItem{{CartItemID: 1, Quantity: 1}},
		ReceiverName:    "Alice",
		ReceiverPhone:   "+8613800138000",
		ShippingAddress: "Shanghai",
	})
	if err != nil {
		t.Fatalf("create order: %v", err)
	}
	if got != order || checkout.calls != 0 {
		t.Fatalf("order/checkout calls = %p/%d, want %p/0", got, checkout.calls, order)
	}
}

func TestOrderServiceCreateRejectsCheckoutConflict(t *testing.T) {
	ctx := context.Background()
	orderService, repository, _, _ := newTestServiceWithCheckout(t)

	repository.EXPECT().
		ClaimCheckout(ctx, nil, 7, gomock.Any()).
		Return(model.CheckoutClaimResult{
			OrderID:     42,
			RequestHash: "different-request",
		}, nil)

	_, err := orderService.Create(ctx, 7, service.CreateOrderInput{
		CheckoutKey:     testCheckoutKey,
		Items:           []model.CreateOrderItem{{CartItemID: 1, Quantity: 1}},
		ReceiverName:    "Alice",
		ReceiverPhone:   "+8613800138000",
		ShippingAddress: "Shanghai",
	})
	if !errors.Is(err, apperr.ErrCheckoutConflict) {
		t.Fatalf("error = %v, want %v", err, apperr.ErrCheckoutConflict)
	}
}

func TestOrderServiceCreateRejectsInvalidInput(t *testing.T) {
	tests := []struct {
		name  string
		input service.CreateOrderInput
	}{
		{
			name: "invalid checkout key",
			input: service.CreateOrderInput{
				CheckoutKey:     "not-a-uuid",
				Items:           []model.CreateOrderItem{{CartItemID: 1, Quantity: 1}},
				ReceiverName:    "Alice",
				ReceiverPhone:   "13800138000",
				ShippingAddress: "Shanghai",
			},
		},
		{
			name: "no items",
			input: service.CreateOrderInput{
				CheckoutKey:     testCheckoutKey,
				ReceiverName:    "Alice",
				ReceiverPhone:   "13800138000",
				ShippingAddress: "Shanghai",
			},
		},
		{
			name: "duplicate cart item",
			input: service.CreateOrderInput{
				CheckoutKey: testCheckoutKey,
				Items: []model.CreateOrderItem{
					{CartItemID: 1, Quantity: 1},
					{CartItemID: 1, Quantity: 2},
				},
				ReceiverName:    "Alice",
				ReceiverPhone:   "13800138000",
				ShippingAddress: "Shanghai",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			orderService, _ := newTestService(t)
			_, err := orderService.Create(context.Background(), 7, tt.input)
			if !errors.Is(err, apperr.ErrInvalidCheckout) {
				t.Fatalf("error = %v, want %v", err, apperr.ErrInvalidCheckout)
			}
		})
	}
}

func TestOrderServiceCreateDirect(t *testing.T) {
	ctx := context.Background()
	orderService, repository, checkout, reservation := newTestServiceWithCheckout(t)
	order := &model.Order{ID: 42}

	repository.EXPECT().
		ClaimCheckout(ctx, nil, 7, gomock.Any()).
		DoAndReturn(func(
			_ context.Context,
			_ database.DBTX,
			_ int,
			claim model.CheckoutClaim,
		) (model.CheckoutClaimResult, error) {
			return model.CheckoutClaimResult{
				OrderID:     42,
				RequestHash: claim.RequestHash,
				Created:     true,
			}, nil
		})
	repository.EXPECT().
		LockCatalogSKUs(ctx, nil, []int64{5}).
		Return(map[int]model.CatalogSKU{
			5: {
				SKUID:       5,
				ProductID:   10,
				ProductName: "T-shirt",
				PriceCents:  1999,
				ShopID:      3,
				ShopName:    "Example shop",
				ShopStatus:  "active",
				Status:      "on_shelf",
				Enabled:     true,
			},
		}, nil)
	repository.EXPECT().
		SaveCheckout(ctx, nil, 42, gomock.Any()).
		DoAndReturn(func(
			_ context.Context,
			_ database.DBTX,
			_ int,
			draft model.CheckoutDraft,
		) error {
			if draft.TotalAmountCents != 3998 ||
				len(draft.SubOrders) != 1 ||
				draft.SubOrders[0].Items[0].Quantity != 2 {
				t.Fatalf("draft = %+v", draft)
			}
			return nil
		})
	repository.EXPECT().Get(ctx, 7, 42).Return(order, nil)

	got, err := orderService.CreateDirect(ctx, 7, service.CreateDirectOrderInput{
		CheckoutKey:     testCheckoutKey,
		SKUID:           5,
		Quantity:        2,
		ReceiverName:    "Alice",
		ReceiverPhone:   "+8613800138000",
		ShippingAddress: "Shanghai",
	})
	if err != nil {
		t.Fatalf("create direct order: %v", err)
	}
	if got != order || checkout.calls != 0 {
		t.Fatalf("order/checkout calls = %p/%d, want %p/0", got, checkout.calls, order)
	}
	if len(reservation.frozen) != 1 ||
		reservation.frozen[0][0].SKUID != 5 ||
		reservation.frozen[0][0].Quantity != 2 {
		t.Fatalf("frozen reservations = %+v", reservation.frozen)
	}
}

func TestOrderServiceCreateRejectsUnavailableCatalog(t *testing.T) {
	ctx := context.Background()
	orderService, repository, checkout, reservation := newTestServiceWithCheckout(t)
	checkout.consume = func(
		context.Context,
		database.DBTX,
		int,
		[]checkoutport.Selection,
	) ([]checkoutport.Item, error) {
		return []checkoutport.Item{{ID: 1, ProductID: 10, SKUID: 5, Quantity: 1}}, nil
	}

	repository.EXPECT().
		ClaimCheckout(ctx, nil, 7, gomock.Any()).
		DoAndReturn(func(
			_ context.Context,
			_ database.DBTX,
			_ int,
			claim model.CheckoutClaim,
		) (model.CheckoutClaimResult, error) {
			return model.CheckoutClaimResult{
				OrderID:     42,
				RequestHash: claim.RequestHash,
				Created:     true,
			}, nil
		})
	repository.EXPECT().
		LockCatalogSKUs(ctx, nil, []int64{5}).
		Return(map[int]model.CatalogSKU{5: {SKUID: 5, Status: "off_shelf"}}, nil)

	_, err := orderService.Create(ctx, 7, service.CreateOrderInput{
		CheckoutKey:     testCheckoutKey,
		Items:           []model.CreateOrderItem{{CartItemID: 1, Quantity: 1}},
		ReceiverName:    "Alice",
		ReceiverPhone:   "+8613800138000",
		ShippingAddress: "Shanghai",
	})
	if !errors.Is(err, apperr.ErrProductUnavailable) {
		t.Fatalf("error = %v, want %v", err, apperr.ErrProductUnavailable)
	}
	if len(reservation.frozen) != 0 {
		t.Fatalf("frozen reservations = %+v, want none", reservation.frozen)
	}
}

func TestOrderServiceCreateMapsInsufficientStock(t *testing.T) {
	ctx := context.Background()
	orderService, repository, checkout, reservation := newTestServiceWithCheckout(t)
	checkout.consume = func(
		context.Context,
		database.DBTX,
		int,
		[]checkoutport.Selection,
	) ([]checkoutport.Item, error) {
		return []checkoutport.Item{{ID: 1, ProductID: 10, SKUID: 5, Quantity: 1}}, nil
	}
	reservation.freezeErr = inventoryapperr.ErrInsufficientStock

	repository.EXPECT().
		ClaimCheckout(ctx, nil, 7, gomock.Any()).
		DoAndReturn(func(
			_ context.Context,
			_ database.DBTX,
			_ int,
			claim model.CheckoutClaim,
		) (model.CheckoutClaimResult, error) {
			return model.CheckoutClaimResult{
				OrderID:     42,
				RequestHash: claim.RequestHash,
				Created:     true,
			}, nil
		})
	repository.EXPECT().
		LockCatalogSKUs(ctx, nil, []int64{5}).
		Return(map[int]model.CatalogSKU{
			5: {SKUID: 5, Status: "on_shelf", ShopStatus: "active", Enabled: true},
		}, nil)

	_, err := orderService.Create(ctx, 7, service.CreateOrderInput{
		CheckoutKey:     testCheckoutKey,
		Items:           []model.CreateOrderItem{{CartItemID: 1, Quantity: 1}},
		ReceiverName:    "Alice",
		ReceiverPhone:   "+8613800138000",
		ShippingAddress: "Shanghai",
	})
	if !errors.Is(err, apperr.ErrInsufficientStock) {
		t.Fatalf("error = %v, want %v", err, apperr.ErrInsufficientStock)
	}
}

func TestOrderServiceCreateDirectRejectsInvalidInput(t *testing.T) {
	valid := service.CreateDirectOrderInput{
		CheckoutKey:     testCheckoutKey,
		SKUID:           5,
		Quantity:        2,
		ReceiverName:    "Alice",
		ReceiverPhone:   "13800138000",
		ShippingAddress: "Shanghai",
	}
	tests := []struct {
		name   string
		mutate func(*service.CreateDirectOrderInput)
	}{
		{
			name: "invalid checkout key",
			mutate: func(input *service.CreateDirectOrderInput) {
				input.CheckoutKey = "not-a-uuid"
			},
		},
		{
			name: "invalid sku",
			mutate: func(input *service.CreateDirectOrderInput) {
				input.SKUID = 0
			},
		},
		{
			name: "quantity too large",
			mutate: func(input *service.CreateDirectOrderInput) {
				input.Quantity = math.MaxInt32 + 1
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			input := valid
			tt.mutate(&input)
			orderService, _ := newTestService(t)

			_, err := orderService.CreateDirect(context.Background(), 7, input)
			if !errors.Is(err, apperr.ErrInvalidCheckout) {
				t.Fatalf("error = %v, want %v", err, apperr.ErrInvalidCheckout)
			}
		})
	}
}

func TestOrderServiceListAndGet(t *testing.T) {
	ctx := context.Background()
	orderService, repository := newTestService(t)

	repository.EXPECT().
		List(ctx, 7, model.OrderListFilter{Page: 1, PageSize: 10}).
		Return(&model.OrderListResult{
			Orders:   []model.OrderSummary{{ID: 3}},
			Page:     1,
			PageSize: 10,
			Total:    1,
		}, nil)
	orders, err := orderService.List(ctx, 7, model.OrderListFilter{})
	if err != nil {
		t.Fatalf("list orders: %v", err)
	}
	if len(orders.Orders) != 1 || orders.Orders[0].ID != 3 {
		t.Fatalf("orders = %+v, want order 3", orders)
	}

	if _, err := orderService.List(ctx, 7, model.OrderListFilter{PageSize: 101}); !errors.Is(err, apperr.ErrInvalidOrderList) {
		t.Fatalf("error = %v, want %v", err, apperr.ErrInvalidOrderList)
	}
	if _, err := orderService.Get(ctx, 7, 0); !errors.Is(err, apperr.ErrInvalidOrderID) {
		t.Fatalf("error = %v, want %v", err, apperr.ErrInvalidOrderID)
	}
}

func TestOrderServiceGetReconcilesPendingPayment(t *testing.T) {
	ctx := context.Background()
	orderService, repository := newTestService(t)
	reconciler := &fakePaymentReconciler{changed: true}
	orderService.SetPaymentReconciler(reconciler)

	repository.EXPECT().
		Get(ctx, 7, 42).
		Return(&model.Order{ID: 42, Status: model.OrderStatusPendingPayment}, nil)
	repository.EXPECT().
		Get(ctx, 7, 42).
		Return(&model.Order{ID: 42, Status: model.OrderStatusPaid}, nil)

	order, err := orderService.Get(ctx, 7, 42)
	if err != nil {
		t.Fatalf("get order: %v", err)
	}
	if order.Status != model.OrderStatusPaid || reconciler.calls != 1 {
		t.Fatalf("order/reconcile calls = %+v/%d", order, reconciler.calls)
	}
}

func TestOrderServiceSettlePayment(t *testing.T) {
	ctx := context.Background()
	paidAt := time.Now().UTC()

	t.Run("marks a pending order paid", func(t *testing.T) {
		orderService, repository := newTestService(t)
		repository.EXPECT().
			LockSettlementTarget(ctx, nil, 8).
			Return(&model.PaymentTarget{
				OrderID:   8,
				Status:    model.OrderStatusPendingPayment,
				CreatedAt: paidAt.Add(-time.Minute),
			}, nil)
		repository.EXPECT().MarkPaid(ctx, nil, 8, paidAt).Return(nil)
		repository.EXPECT().MarkSubOrdersAwaitingShipment(ctx, nil, 8).Return(nil)

		status, err := orderService.SettlePayment(ctx, nil, 8, paidAt)
		if err != nil {
			t.Fatalf("settle payment: %v", err)
		}
		if status != paymentport.OrderStatusPaid {
			t.Fatalf("status = %s, want paid", status)
		}
	})

	t.Run("rejects an expired order", func(t *testing.T) {
		orderService, repository := newTestService(t)
		repository.EXPECT().
			LockSettlementTarget(ctx, nil, 8).
			Return(&model.PaymentTarget{
				OrderID:   8,
				Status:    model.OrderStatusPendingPayment,
				CreatedAt: paidAt.Add(-model.PendingPaymentTTL - time.Second),
			}, nil)

		_, err := orderService.SettlePayment(ctx, nil, 8, paidAt)
		var expired *paymentport.OrderExpiredError
		if !errors.As(err, &expired) || expired.OrderID != 8 {
			t.Fatalf("error = %v, want expired order 8", err)
		}
	})

	t.Run("is idempotent for a paid order", func(t *testing.T) {
		orderService, repository := newTestService(t)
		repository.EXPECT().
			LockSettlementTarget(ctx, nil, 8).
			Return(&model.PaymentTarget{OrderID: 8, Status: model.OrderStatusPaid}, nil)

		status, err := orderService.SettlePayment(ctx, nil, 8, paidAt)
		if err != nil {
			t.Fatalf("settle payment: %v", err)
		}
		if status != paymentport.OrderStatusPaid {
			t.Fatalf("status = %s, want paid", status)
		}
	})
}

func TestOrderServiceShipSubOrder(t *testing.T) {
	ctx := context.Background()
	shippedAt := time.Now().UTC()
	orderService, repository, _, reservation := newTestServiceWithCheckout(t)
	target := &model.ShipmentTarget{
		SubOrderID: 12,
		OrderID:    8,
		ShopID:     4,
		Status:     model.SubOrderStatusAwaitingShipment,
		Items: []model.ShipmentItem{
			{SKUID: 5, ProductName: "Keyboard", Quantity: 2},
		},
	}

	repository.EXPECT().LoadShippingTarget(ctx, nil, 4, 12, false).Return(target, nil)
	repository.EXPECT().LockOrder(ctx, nil, 8).Return(nil)
	repository.EXPECT().LoadShippingTarget(ctx, nil, 4, 12, true).Return(target, nil)
	repository.EXPECT().MarkSubOrderShipped(ctx, nil, 12, shippedAt).Return(nil)
	repository.EXPECT().
		LoadSubOrderStatusCounts(ctx, nil, 8).
		Return(model.SubOrderStatusCounts{Total: 1, Shipped: 1}, nil)
	repository.EXPECT().SetOrderStatus(ctx, nil, 8, model.OrderStatusShipped).Return(nil)

	got, transitioned, err := orderService.ShipSubOrder(ctx, nil, 4, 12, shippedAt)
	if err != nil {
		t.Fatalf("ship sub-order: %v", err)
	}
	if !transitioned || got.Status != string(model.SubOrderStatusShipped) {
		t.Fatalf("target/transitioned = %+v/%t, want shipped/true", got, transitioned)
	}
	if len(reservation.committed) != 1 ||
		reservation.committed[0][0].SKUID != 5 ||
		reservation.committed[0][0].Quantity != 2 {
		t.Fatalf("committed reservations = %+v", reservation.committed)
	}
}

func TestOrderServiceCompleteSubOrder(t *testing.T) {
	ctx := context.Background()
	deliveredAt := time.Now().UTC()
	orderService, repository := newTestService(t)
	target := &model.ShipmentTarget{
		SubOrderID: 12,
		OrderID:    8,
		Status:     model.SubOrderStatusShipped,
	}

	repository.EXPECT().LoadShippingTarget(ctx, nil, 0, 12, false).Return(target, nil)
	repository.EXPECT().LockOrder(ctx, nil, 8).Return(nil)
	repository.EXPECT().LoadShippingTarget(ctx, nil, 0, 12, true).Return(target, nil)
	repository.EXPECT().MarkSubOrderCompleted(ctx, nil, 12, deliveredAt).Return(nil)
	repository.EXPECT().
		LoadSubOrderStatusCounts(ctx, nil, 8).
		Return(model.SubOrderStatusCounts{Total: 1, Completed: 1}, nil)
	repository.EXPECT().SetOrderStatus(ctx, nil, 8, model.OrderStatusCompleted).Return(nil)

	if err := orderService.CompleteSubOrder(ctx, nil, 12, deliveredAt); err != nil {
		t.Fatalf("complete sub-order: %v", err)
	}
}
