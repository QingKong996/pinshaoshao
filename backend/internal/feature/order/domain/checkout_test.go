package domain_test

import (
	"errors"
	"math"
	"testing"
	"time"

	"pinshaoshao/internal/feature/order/domain"
)

func TestNewOrderRejectsAmountOverflow(t *testing.T) {
	tests := []struct {
		name  string
		items []domain.CheckoutItem
	}{
		{
			name: "line multiplication",
			items: []domain.CheckoutItem{{
				ShopID:         1,
				ProductID:      2,
				SKUID:          3,
				UnitPriceCents: math.MaxInt64,
				Quantity:       2,
			}},
		},
		{
			name: "sub-order addition",
			items: []domain.CheckoutItem{
				{
					ShopID:         1,
					ProductID:      2,
					SKUID:          3,
					UnitPriceCents: math.MaxInt64,
					Quantity:       1,
				},
				{
					ShopID:         1,
					ProductID:      4,
					SKUID:          5,
					UnitPriceCents: 1,
					Quantity:       1,
				},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := domain.NewOrder(tt.items, time.Now())
			if !errors.Is(err, domain.ErrOrderAmountInvalid) {
				t.Fatalf("error = %v, want %v", err, domain.ErrOrderAmountInvalid)
			}
		})
	}
}

func TestNewOrderAllowsZeroPrice(t *testing.T) {
	draft, err := domain.NewOrder([]domain.CheckoutItem{{
		ShopID:    1,
		ProductID: 2,
		SKUID:     3,
		Quantity:  1,
	}}, time.Now())
	if err != nil {
		t.Fatalf("create checkout draft: %v", err)
	}
	if draft.Status != domain.OrderStatusPaid ||
		draft.SubOrders[0].Status != domain.SubOrderStatusAwaitingShipment {
		t.Fatalf("draft status = %s/%s, want paid/awaiting shipment", draft.Status, draft.SubOrders[0].Status)
	}
}
