package infrastructure

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"pinshaoshao/internal/feature/payment/domain"
	"pinshaoshao/internal/outbox"
)

type providerCloser interface {
	ClosePayment(ctx context.Context, providerPaymentNo string) error
}

type providerCloseHandler struct {
	gateway providerCloser
}

func NewProviderCloseHandler(gateway providerCloser) outbox.Handler {
	return &providerCloseHandler{gateway: gateway}
}

func (h *providerCloseHandler) Handle(ctx context.Context, event outbox.Event) error {
	var payload struct {
		ProviderTransactionID string `json:"provider_transaction_id"`
	}
	if err := json.Unmarshal(event.Payload, &payload); err != nil {
		return outbox.Permanent(fmt.Errorf("decode payment close event: %w", err))
	}
	providerTransactionID := strings.TrimSpace(payload.ProviderTransactionID)
	if providerTransactionID == "" {
		return outbox.Permanent(fmt.Errorf("payment close event has no provider transaction"))
	}

	err := h.gateway.ClosePayment(ctx, providerTransactionID)
	switch {
	case err == nil, errors.Is(err, domain.ErrPaymentProviderNotFound):
		return nil
	case errors.Is(err, domain.ErrPaymentConflict),
		errors.Is(err, domain.ErrPaymentProviderInvalid):
		return outbox.Permanent(err)
	default:
		return err
	}
}
