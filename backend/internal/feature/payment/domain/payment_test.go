package domain

import (
	"errors"
	"testing"
	"time"
)

func TestPaymentMarkSucceededAcceptsLateCallbackAfterClose(t *testing.T) {
	existingProviderNo := "provider-1"
	paidAt := time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)
	payment := &Payment{
		Status:                PaymentStatusClosed,
		ProviderTransactionID: &existingProviderNo,
	}

	if err := payment.MarkSucceeded(existingProviderNo, paidAt); err != nil {
		t.Fatalf("mark closed payment succeeded: %v", err)
	}
	if payment.Status != PaymentStatusSucceeded ||
		payment.PaidAt == nil ||
		!payment.PaidAt.Equal(paidAt) {
		t.Fatalf("payment = %+v, want succeeded at %s", payment, paidAt)
	}
}

func TestPaymentMarkSucceededRejectsDifferentProviderAfterClose(t *testing.T) {
	existingProviderNo := "provider-1"
	payment := &Payment{
		Status:                PaymentStatusClosed,
		ProviderTransactionID: &existingProviderNo,
	}

	err := payment.MarkSucceeded("provider-2", time.Now())
	if !errors.Is(err, ErrPaymentConflict) {
		t.Fatalf("error = %v, want %v", err, ErrPaymentConflict)
	}
}

func TestNewDuplicateRefundIsDeterministic(t *testing.T) {
	payment := &Payment{
		ID:          7,
		PaymentNo:   "4f2614df-f674-4b5e-a9e4-3fc5e7f62013",
		AmountCents: 1999,
	}
	providerTransactionID := "8ad23f19-24f5-48b8-bbc7-243e1f1e0a98"

	first := NewDuplicateRefund(payment, providerTransactionID)
	second := NewDuplicateRefund(payment, providerTransactionID)

	if first.RefundNo != second.RefundNo ||
		first.PaymentID != payment.ID ||
		first.AmountCents != payment.AmountCents ||
		first.Currency != CurrencyCNY {
		t.Fatalf("refunds = %+v/%+v", first, second)
	}
}

func TestPaymentSettleDistinguishesReplayFromDuplicate(t *testing.T) {
	paidAt := time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)
	payment := &Payment{ID: 7, Status: PaymentStatusPending, AmountCents: 1999}
	callback := PaidCallback{AmountCents: 1999, ProviderTransactionID: "first", PaidAt: paidAt}
	first, err := payment.Settle(callback)
	if err != nil || !first.Changed || first.DuplicateRefund != nil {
		t.Fatalf("first settlement = %+v, %v", first, err)
	}
	replay, err := payment.Settle(callback)
	if err != nil || replay.Changed || replay.DuplicateRefund != nil {
		t.Fatalf("replayed settlement = %+v, %v", replay, err)
	}
	callback.ProviderTransactionID = "second"
	duplicate, err := payment.Settle(callback)
	if err != nil || duplicate.Changed || duplicate.DuplicateRefund == nil || duplicate.DuplicateRefund.ProviderTransactionID != "second" {
		t.Fatalf("duplicate settlement = %+v, %v", duplicate, err)
	}
	if *payment.ProviderTransactionID != "first" || !payment.PaidAt.Equal(paidAt) {
		t.Fatalf("duplicate settlement mutated payment: %+v", payment)
	}
}
