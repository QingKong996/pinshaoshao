package domain_test

import (
	"errors"
	"testing"
	"time"

	"pinshaoshao/internal/feature/order/domain"
)

func TestOrderSettlementAtExpiry(t *testing.T) {
	createdAt := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
	order := domain.Order{
		Status:    domain.OrderStatusPendingPayment,
		CreatedAt: createdAt,
		SubOrders: []domain.SubOrder{{Status: domain.SubOrderStatusPendingPayment}},
	}
	expiresAt := order.ExpiresAt()
	if changed, err := order.SettlePayment(expiresAt.Add(time.Nanosecond)); changed || !errors.Is(err, domain.ErrOrderExpired) {
		t.Fatalf("late settlement = %t/%v, want unchanged and expired", changed, err)
	}
	if order.Status != domain.OrderStatusPendingPayment || order.PaidAt != nil || order.SubOrders[0].Status != domain.SubOrderStatusPendingPayment {
		t.Fatalf("late settlement mutated order: %+v", order)
	}
	if changed, err := order.SettlePayment(expiresAt); !changed || err != nil {
		t.Fatalf("settlement at expiry = %t/%v, want changed without error", changed, err)
	}
	if order.Status != domain.OrderStatusPaid || order.PaidAt == nil || !order.PaidAt.Equal(expiresAt) || order.SubOrders[0].Status != domain.SubOrderStatusAwaitingShipment {
		t.Fatalf("settled order = %+v", order)
	}
	if changed, err := order.SettlePayment(expiresAt.Add(time.Second)); changed || err != nil || !order.PaidAt.Equal(expiresAt) {
		t.Fatalf("replayed settlement = %t/%v, want unchanged without error", changed, err)
	}
}

func TestOrderCancellationTransitions(t *testing.T) {
	order := domain.Order{
		Status:    domain.OrderStatusPendingPayment,
		SubOrders: []domain.SubOrder{{Status: domain.SubOrderStatusPendingPayment}},
	}
	if changed, err := order.Cancel(); !changed || err != nil {
		t.Fatalf("pending order cancellation = %t/%v, want changed without error", changed, err)
	}
	if order.Status != domain.OrderStatusCancelled || order.SubOrders[0].Status != domain.SubOrderStatusCancelled {
		t.Fatalf("cancelled order = %+v", order)
	}
	if changed, err := order.Cancel(); changed || err != nil {
		t.Fatalf("replayed cancellation = %t/%v, want unchanged without error", changed, err)
	}

	paidOrder := domain.Order{
		Status:    domain.OrderStatusPaid,
		SubOrders: []domain.SubOrder{{Status: domain.SubOrderStatusAwaitingShipment}},
	}
	if changed, err := paidOrder.Cancel(); changed || !errors.Is(err, domain.ErrOrderCannotCancel) {
		t.Fatalf("paid order cancellation = %t/%v, want unchanged and not cancellable", changed, err)
	}
	if paidOrder.Status != domain.OrderStatusPaid || paidOrder.SubOrders[0].Status != domain.SubOrderStatusAwaitingShipment {
		t.Fatalf("rejected cancellation mutated order: %+v", paidOrder)
	}
}

func TestSubOrderFulfillment(t *testing.T) {
	subOrder := domain.SubOrder{Status: domain.SubOrderStatusAwaitingShipment}
	if changed, err := subOrder.Complete(); changed || !errors.Is(err, domain.ErrSubOrderNotShippable) {
		t.Fatalf("completion before shipping = %t/%v", changed, err)
	}
	if changed, err := subOrder.Ship(); changed || !errors.Is(err, domain.ErrOrderStateInvalid) {
		t.Fatalf("shipping without items = %t/%v", changed, err)
	}
	subOrder.Items = []domain.OrderItem{{SKUID: 2, Quantity: 1}}
	if changed, err := subOrder.Ship(); !changed || err != nil || subOrder.Status != domain.SubOrderStatusShipped {
		t.Fatalf("shipping = %t/%v, status = %s", changed, err, subOrder.Status)
	}
	if changed, err := subOrder.Complete(); !changed || err != nil || subOrder.Status != domain.SubOrderStatusCompleted {
		t.Fatalf("completion = %t/%v, status = %s", changed, err, subOrder.Status)
	}
	if changed, err := subOrder.Ship(); changed || err != nil || subOrder.Status != domain.SubOrderStatusCompleted {
		t.Fatalf("replayed shipment = %t/%v, status = %s", changed, err, subOrder.Status)
	}
}
