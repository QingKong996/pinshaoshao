package infrastructure

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"pinshaoshao/internal/feature/payment/application"
	"strings"
	"time"

	"pinshaoshao/internal/feature/payment/domain"

	"pinshaoshao/internal/outbox"

	"github.com/google/uuid"
)

type duplicateRefundGateway interface {
	RefundPayment(
		ctx context.Context,
		providerPaymentNo string,
		input application.ProviderRefundRequest,
	) (*application.ProviderRefundResult, error)
}

type duplicateRefundHandler struct {
	gateway duplicateRefundGateway
}

func NewDuplicateRefundHandler(gateway duplicateRefundGateway) outbox.Handler {
	return &duplicateRefundHandler{gateway: gateway}
}

func (h *duplicateRefundHandler) Handle(ctx context.Context, event outbox.Event) error {
	var payload struct {
		PaymentNo             string `json:"payment_no"`
		ProviderTransactionID string `json:"provider_transaction_id"`
		RefundNo              string `json:"refund_no"`
		AmountCents           int64  `json:"amount_cents"`
		Currency              string `json:"currency"`
	}
	if err := json.Unmarshal(event.Payload, &payload); err != nil {
		return outbox.Permanent(fmt.Errorf("decode duplicate payment refund event: %w", err))
	}
	payload.PaymentNo = strings.TrimSpace(payload.PaymentNo)
	payload.ProviderTransactionID = strings.TrimSpace(payload.ProviderTransactionID)
	payload.RefundNo = strings.TrimSpace(payload.RefundNo)
	if _, err := uuid.Parse(payload.PaymentNo); err != nil {
		return outbox.Permanent(errors.New("duplicate payment refund event has invalid payment number"))
	}
	if _, err := uuid.Parse(payload.ProviderTransactionID); err != nil {
		return outbox.Permanent(errors.New("duplicate payment refund event has invalid provider transaction"))
	}
	if _, err := uuid.Parse(payload.RefundNo); err != nil {
		return outbox.Permanent(errors.New("duplicate payment refund event has invalid refund number"))
	}
	if payload.AmountCents <= 0 ||
		strings.ToUpper(payload.Currency) != domain.CurrencyCNY {
		return outbox.Permanent(errors.New("duplicate payment refund event has invalid amount"))
	}

	result, err := h.gateway.RefundPayment(
		ctx,
		payload.ProviderTransactionID,
		application.ProviderRefundRequest{
			RefundNo:     payload.RefundNo,
			AmountCents:  payload.AmountCents,
			Reason:       "duplicate_provider_payment",
			Currency:     domain.CurrencyCNY,
			MerchantNo:   payload.PaymentNo,
			ProviderTxID: payload.ProviderTransactionID,
		},
	)
	if err != nil {
		if errors.Is(err, domain.ErrPaymentConflict) ||
			errors.Is(err, domain.ErrPaymentProviderInvalid) {
			return outbox.Permanent(err)
		}
		return err
	}
	if result == nil ||
		result.RefundNo != payload.RefundNo ||
		result.AmountCents != payload.AmountCents ||
		result.Status != "succeeded" ||
		strings.TrimSpace(result.ProviderRefundNo) == "" ||
		result.RefundedAt.IsZero() {
		return outbox.Permanent(domain.ErrPaymentProviderInvalid)
	}

	slog.InfoContext(
		ctx,
		"duplicate provider payment refunded",
		"alert",
		"payment_duplicate_refunded",
		"event_id",
		event.ID,
		"payment_no",
		payload.PaymentNo,
		"refund_no",
		payload.RefundNo,
		"amount_cents",
		payload.AmountCents,
		"refunded_at",
		result.RefundedAt.UTC().Format(time.RFC3339),
	)
	return nil
}
