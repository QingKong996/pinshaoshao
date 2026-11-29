package model_test

import (
	"errors"
	"math"
	"testing"
	"time"

	"pinshaoshao/internal/feature/order/apperr"
	"pinshaoshao/internal/feature/order/model"
)

func TestNewCheckoutDraftRejectsAmountOverflow(t *testing.T) {
	tests := []struct {
		name  string
		items []model.CheckoutItem
	}{
		{
			name: "line multiplication",
			items: []model.CheckoutItem{{
				ShopID:         1,
				ProductID:      2,
				SKUID:          3,
				UnitPriceCents: math.MaxInt64,
				Quantity:       2,
			}},
		},
		{
			name: "sub-order addition",
			items: []model.CheckoutItem{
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
			_, err := model.NewCheckoutDraft(tt.items, time.Now())
			if !errors.Is(err, apperr.ErrOrderAmountInvalid) {
				t.Fatalf("error = %v, want %v", err, apperr.ErrOrderAmountInvalid)
			}
		})
	}
}

func TestNewCheckoutDraftAllowsZeroPrice(t *testing.T) {
	draft, err := model.NewCheckoutDraft([]model.CheckoutItem{{
		ShopID:    1,
		ProductID: 2,
		SKUID:     3,
		Quantity:  1,
	}}, time.Now())
	if err != nil {
		t.Fatalf("create checkout draft: %v", err)
	}
	if draft.Status != model.OrderStatusPaid ||
		draft.SubOrders[0].Status != model.SubOrderStatusAwaitingShipment {
		t.Fatalf("draft status = %s/%s, want paid/awaiting shipment", draft.Status, draft.SubOrders[0].Status)
	}
}
