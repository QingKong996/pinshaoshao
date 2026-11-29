package payment

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"pinshaoshao/internal/feature/payment/apperr"
	"pinshaoshao/internal/feature/payment/model"
	"pinshaoshao/internal/outbox"

	"github.com/google/uuid"
)

type duplicateRefundGateway interface {
	RefundPayment(
		ctx context.Context,
		providerPaymentNo string,
		input model.ProviderRefundRequest,
	) (*model.ProviderRefundResult, error)
}

type duplicateRefundHandler struct {
	gateway duplicateRefundGateway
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
		strings.ToUpper(payload.Currency) != model.CurrencyCNY {
		return outbox.Permanent(errors.New("duplicate payment refund event has invalid amount"))
	}

	result, err := h.gateway.RefundPayment(
		ctx,
		payload.ProviderTransactionID,
		model.ProviderRefundRequest{
			RefundNo:     payload.RefundNo,
			AmountCents:  payload.AmountCents,
			Reason:       "duplicate_provider_payment",
			Currency:     model.CurrencyCNY,
			MerchantNo:   payload.PaymentNo,
			ProviderTxID: payload.ProviderTransactionID,
		},
	)
	if err != nil {
		if errors.Is(err, apperr.ErrPaymentConflict) ||
			errors.Is(err, apperr.ErrPaymentProviderInvalid) {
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
		return outbox.Permanent(apperr.ErrPaymentProviderInvalid)
	}

	slog.InfoContext(
		ctx,
		"duplicate provider payment refunded",
		"alert",
		"payment_duplicate_refunded",
		"payment_no",
		payload.PaymentNo,
		"provider_transaction_id",
		payload.ProviderTransactionID,
		"refund_no",
		payload.RefundNo,
		"amount_cents",
		payload.AmountCents,
		"refunded_at",
		result.RefundedAt.UTC().Format(time.RFC3339),
	)
	return nil
}
