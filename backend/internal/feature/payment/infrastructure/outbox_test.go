package infrastructure

import (
	"context"
	"encoding/json"
	"errors"
	"pinshaoshao/internal/feature/payment/application"
	"testing"
	"time"

	"pinshaoshao/internal/feature/payment/domain"

	"pinshaoshao/internal/outbox"
)

type closeGatewayStub struct {
	err      error
	closedNo string
}

type duplicateRefundGatewayStub struct {
	result      *application.ProviderRefundResult
	err         error
	paymentNo   string
	refundInput application.ProviderRefundRequest
}

func (s *duplicateRefundGatewayStub) RefundPayment(
	_ context.Context,
	providerPaymentNo string,
	input application.ProviderRefundRequest,
) (*application.ProviderRefundResult, error) {
	s.paymentNo = providerPaymentNo
	s.refundInput = input
	return s.result, s.err
}

func (s *closeGatewayStub) ClosePayment(_ context.Context, providerPaymentNo string) error {
	s.closedNo = providerPaymentNo
	return s.err
}

func TestProviderCloseHandlerClosesProviderTransaction(t *testing.T) {
	gateway := &closeGatewayStub{}
	handler := &providerCloseHandler{gateway: gateway}
	payload, err := json.Marshal(map[string]string{
		"provider_transaction_id": "provider-1",
	})
	if err != nil {
		t.Fatalf("encode payload: %v", err)
	}

	err = handler.Handle(context.Background(), outbox.Event{Payload: payload})
	if err != nil {
		t.Fatalf("handle event: %v", err)
	}
	if gateway.closedNo != "provider-1" {
		t.Fatalf("closed provider transaction = %q, want provider-1", gateway.closedNo)
	}
}

func TestProviderCloseHandlerMarksInvalidPayloadPermanent(t *testing.T) {
	handler := &providerCloseHandler{gateway: &closeGatewayStub{}}

	tests := []struct {
		name    string
		payload []byte
	}{
		{name: "invalid json", payload: []byte("{")},
		{name: "missing provider transaction", payload: []byte(`{}`)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := handler.Handle(context.Background(), outbox.Event{Payload: tt.payload})
			if !outbox.IsPermanent(err) {
				t.Fatalf("error = %v, want permanent", err)
			}
		})
	}
}

func TestProviderCloseHandlerClassifiesGatewayErrors(t *testing.T) {
	tests := []struct {
		name      string
		err       error
		permanent bool
	}{
		{
			name:      "provider completed payment",
			err:       domain.ErrPaymentConflict,
			permanent: true,
		},
		{
			name:      "provider rejected transaction",
			err:       domain.ErrPaymentProviderInvalid,
			permanent: true,
		},
		{
			name: "provider payment not found treated as closed",
			err:  domain.ErrPaymentProviderNotFound,
		},
		{
			name: "provider unavailable",
			err:  domain.ErrPaymentProviderUnavailable,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler := &providerCloseHandler{gateway: &closeGatewayStub{err: tt.err}}
			payload, err := json.Marshal(map[string]string{
				"provider_transaction_id": "provider-1",
			})
			if err != nil {
				t.Fatalf("encode payload: %v", err)
			}

			got := handler.Handle(context.Background(), outbox.Event{Payload: payload})
			if errors.Is(tt.err, domain.ErrPaymentProviderNotFound) {
				if got != nil {
					t.Fatalf("error = %v, want nil", got)
				}
				return
			}
			if !errors.Is(got, tt.err) {
				t.Fatalf("error = %v, want %v", got, tt.err)
			}
			if outbox.IsPermanent(got) != tt.permanent {
				t.Fatalf("permanent = %t, want %t", outbox.IsPermanent(got), tt.permanent)
			}
		})
	}
}

func TestDuplicateRefundHandlerRefundsOrphanTransaction(t *testing.T) {
	const (
		paymentNo   = "4f2614df-f674-4b5e-a9e4-3fc5e7f62013"
		providerNo  = "8ad23f19-24f5-48b8-bbc7-243e1f1e0a98"
		refundNo    = "a1c6cfe8-e77b-4ac2-b8bf-c6a0f56673f1"
		amountCents = 3998
	)
	refundedAt := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	gateway := &duplicateRefundGatewayStub{
		result: &application.ProviderRefundResult{
			RefundNo:         refundNo,
			ProviderRefundNo: "provider-refund-1",
			Status:           "succeeded",
			AmountCents:      amountCents,
			RefundedAt:       refundedAt,
		},
	}
	handler := &duplicateRefundHandler{gateway: gateway}
	payload, err := json.Marshal(map[string]any{
		"payment_no":              paymentNo,
		"provider_transaction_id": providerNo,
		"refund_no":               refundNo,
		"amount_cents":            amountCents,
		"currency":                domain.CurrencyCNY,
	})
	if err != nil {
		t.Fatalf("encode payload: %v", err)
	}

	if err := handler.Handle(context.Background(), outbox.Event{Payload: payload}); err != nil {
		t.Fatalf("handle event: %v", err)
	}
	if gateway.paymentNo != providerNo ||
		gateway.refundInput.RefundNo != refundNo ||
		gateway.refundInput.AmountCents != amountCents ||
		gateway.refundInput.MerchantNo != paymentNo {
		t.Fatalf("refund call = %q/%+v", gateway.paymentNo, gateway.refundInput)
	}
}

func TestDuplicateRefundHandlerClassifiesFailure(t *testing.T) {
	payload := []byte(`{
		"payment_no":"4f2614df-f674-4b5e-a9e4-3fc5e7f62013",
		"provider_transaction_id":"8ad23f19-24f5-48b8-bbc7-243e1f1e0a98",
		"refund_no":"a1c6cfe8-e77b-4ac2-b8bf-c6a0f56673f1",
		"amount_cents":3998,
		"currency":"CNY"
	}`)

	transient := &duplicateRefundHandler{
		gateway: &duplicateRefundGatewayStub{err: domain.ErrPaymentProviderUnavailable},
	}
	if err := transient.Handle(context.Background(), outbox.Event{Payload: payload}); !errors.Is(
		err,
		domain.ErrPaymentProviderUnavailable,
	) || outbox.IsPermanent(err) {
		t.Fatalf("transient error = %v", err)
	}

	permanent := &duplicateRefundHandler{
		gateway: &duplicateRefundGatewayStub{err: domain.ErrPaymentConflict},
	}
	if err := permanent.Handle(context.Background(), outbox.Event{Payload: payload}); !outbox.IsPermanent(
		err,
	) {
		t.Fatalf("permanent error = %v, want permanent", err)
	}

	invalid := &duplicateRefundHandler{
		gateway: &duplicateRefundGatewayStub{
			result: &application.ProviderRefundResult{
				RefundNo:    "a1c6cfe8-e77b-4ac2-b8bf-c6a0f56673f1",
				AmountCents: 1,
				Status:      "succeeded",
				RefundedAt:  time.Now(),
			},
		},
	}
	if err := invalid.Handle(context.Background(), outbox.Event{Payload: payload}); !outbox.IsPermanent(
		err,
	) {
		t.Fatalf("invalid result error = %v, want permanent", err)
	}
}
