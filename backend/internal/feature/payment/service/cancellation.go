package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	cancelport "pinshaoshao/internal/coordination/cancellation/port"
	"pinshaoshao/internal/feature/order/paymentport"
	"pinshaoshao/internal/feature/payment/apperr"
	"pinshaoshao/internal/feature/payment/model"
)

func (s *PaymentService) CloseForCancellation(
	ctx context.Context,
	orderID int,
	mode cancelport.CloseMode,
) (*cancelport.CloseResult, error) {
	payment, err := s.repository.GetByOrderForUpdate(ctx, orderID)
	if errors.Is(err, apperr.ErrPaymentNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("service.ClosePaymentForOrder: %w", err)
	}

	providerConfirmed := mode == cancelport.CloseModeProviderConfirmed
	settlementPending := mode == cancelport.CloseModeSettlementPending
	result := &cancelport.CloseResult{
		ProviderCloseRequired: payment.ProviderTransactionID != nil ||
			payment.ProviderCreateAttemptedAt != nil,
	}
	stopReconciliation := providerConfirmed ||
		(payment.ProviderTransactionID == nil && payment.ProviderCreateAttemptedAt == nil)
	enqueueProviderClose := func() error {
		if providerConfirmed || settlementPending || payment.ProviderTransactionID == nil {
			return nil
		}
		if err := s.repository.EnqueueProviderCloseByID(
			ctx,
			payment.ID,
			payment.PaymentNo,
			*payment.ProviderTransactionID,
		); err != nil {
			return fmt.Errorf("service.ClosePaymentForOrder: %w", err)
		}
		return nil
	}

	switch payment.Status {
	case model.PaymentStatusClosed:
		if stopReconciliation {
			if err := s.repository.SaveClosed(ctx, payment, true); err != nil {
				return nil, fmt.Errorf("service.ClosePaymentForOrder: %w", err)
			}
		}
		if err := enqueueProviderClose(); err != nil {
			return nil, err
		}
		return result, nil
	case model.PaymentStatusSucceeded:
		result.AlreadySettled = true
		return result, nil
	}

	if err := payment.MarkClosed(time.Now()); err != nil {
		return nil, err
	}
	if err := s.repository.SaveClosed(ctx, payment, stopReconciliation); err != nil {
		return nil, fmt.Errorf("service.ClosePaymentForOrder: %w", err)
	}
	result.Transitioned = true
	if err := enqueueProviderClose(); err != nil {
		return nil, err
	}
	return result, nil
}

func (s *PaymentService) CloseProviderForUserOrder(
	ctx context.Context,
	userID int,
	orderID int,
) (cancelport.ProviderCloseOutcome, error) {
	target, err := s.repository.GetProviderCloseTargetForUser(ctx, userID, orderID)
	if err != nil {
		return cancelport.ProviderCloseNotNeeded, err
	}
	return s.closeProviderTarget(ctx, target)
}

func (s *PaymentService) CloseProviderForOrder(
	ctx context.Context,
	orderID int,
) (cancelport.ProviderCloseOutcome, error) {
	target, err := s.repository.GetProviderCloseTarget(ctx, orderID)
	if err != nil {
		return cancelport.ProviderCloseNotNeeded, err
	}
	return s.closeProviderTarget(ctx, target)
}

func (s *PaymentService) closeProviderTarget(
	ctx context.Context,
	target *model.ProviderCloseTarget,
) (cancelport.ProviderCloseOutcome, error) {
	if target == nil {
		return cancelport.ProviderCloseNotNeeded, nil
	}
	if target.Status == model.PaymentStatusSucceeded {
		return cancelport.ProviderCloseAlreadyPaid, nil
	}
	if target.OrderStatus != string(paymentport.OrderStatusPendingPayment) &&
		target.Status == model.PaymentStatusClosed {
		return cancelport.ProviderCloseNotNeeded, nil
	}
	if target.ProviderTransactionID == nil && target.ProviderCreateAttemptedAt == nil {
		return cancelport.ProviderCloseNotNeeded, nil
	}
	if s.gateway == nil {
		return cancelport.ProviderCloseNotNeeded, apperr.ErrInternalServer
	}

	if target.ProviderTransactionID != nil && strings.TrimSpace(*target.ProviderTransactionID) != "" {
		return s.closeKnownProviderTransaction(ctx, target, strings.TrimSpace(*target.ProviderTransactionID))
	}

	queryCtx, cancel := context.WithTimeout(ctx, reconciliationTimeout)
	result, err := s.gateway.GetPaymentByMerchantNo(queryCtx, target.PaymentNo)
	cancel()
	if err != nil {
		if errors.Is(err, apperr.ErrPaymentProviderNotFound) {
			if target.ProviderCreateAttemptedAt != nil &&
				time.Since(*target.ProviderCreateAttemptedAt) < inFlightCreateGrace {
				return cancelport.ProviderCloseNotNeeded, apperr.ErrPaymentProviderUnavailable
			}
			return cancelport.ProviderCloseUnconfirmed, nil
		}
		return cancelport.ProviderCloseNotNeeded, err
	}
	if err := validateProviderLookupResult(target.PaymentNo, "", target.AmountCents, result); err != nil {
		return cancelport.ProviderCloseNotNeeded, err
	}

	switch result.Status {
	case providerPaidStatus:
		if _, err := s.settleProviderResult(ctx, target.PaymentNo, result); err != nil {
			return cancelport.ProviderCloseNotNeeded, err
		}
		return cancelport.ProviderCloseAlreadyPaid, nil
	case providerClosedStatus:
		if err := s.repository.SetProviderTransaction(ctx, target.PaymentNo, result.PaymentNo); err != nil {
			return cancelport.ProviderCloseNotNeeded, fmt.Errorf(
				"record closed provider payment: %w",
				err,
			)
		}
		return cancelport.ProviderCloseConfirmed, nil
	case providerPendingStatus:
		if err := s.repository.SetProviderTransaction(ctx, target.PaymentNo, result.PaymentNo); err != nil {
			return cancelport.ProviderCloseNotNeeded, fmt.Errorf(
				"record pending provider payment: %w",
				err,
			)
		}
		return s.closeKnownProviderTransaction(ctx, target, result.PaymentNo)
	default:
		return cancelport.ProviderCloseNotNeeded, apperr.ErrPaymentProviderInvalid
	}
}

func (s *PaymentService) closeKnownProviderTransaction(
	ctx context.Context,
	target *model.ProviderCloseTarget,
	providerTransactionID string,
) (cancelport.ProviderCloseOutcome, error) {
	closeCtx, cancel := context.WithTimeout(ctx, reconciliationTimeout)
	err := s.gateway.ClosePayment(closeCtx, providerTransactionID)
	cancel()
	switch {
	case err == nil:
		return cancelport.ProviderCloseConfirmed, nil
	case errors.Is(err, apperr.ErrPaymentProviderNotFound):
		return cancelport.ProviderCloseUnconfirmed, nil
	case errors.Is(err, apperr.ErrPaymentConflict):
		queryCtx, queryCancel := context.WithTimeout(ctx, reconciliationTimeout)
		result, queryErr := s.gateway.GetPayment(queryCtx, providerTransactionID)
		queryCancel()
		if queryErr != nil {
			return cancelport.ProviderCloseNotNeeded, queryErr
		}
		if err := validateProviderLookupResult(
			target.PaymentNo,
			providerTransactionID,
			target.AmountCents,
			result,
		); err != nil {
			return cancelport.ProviderCloseNotNeeded, err
		}
		if result.Status == providerClosedStatus {
			return cancelport.ProviderCloseConfirmed, nil
		}
		if result.Status != providerPaidStatus {
			return cancelport.ProviderCloseNotNeeded, apperr.ErrPaymentProviderInvalid
		}
		if _, err := s.settleProviderResult(ctx, target.PaymentNo, result); err != nil {
			return cancelport.ProviderCloseNotNeeded, err
		}
		return cancelport.ProviderCloseAlreadyPaid, nil
	default:
		return cancelport.ProviderCloseNotNeeded, err
	}
}

func (s *PaymentService) closeOrphanProviderPayment(
	ctx context.Context,
	paymentNo string,
	providerTransactionID string,
) {
	closeErr := s.gateway.ClosePayment(ctx, providerTransactionID)
	if closeErr == nil || errors.Is(closeErr, apperr.ErrPaymentProviderNotFound) {
		return
	}
	slog.ErrorContext(
		ctx,
		"close provider payment after local conflict",
		"payment_no",
		paymentNo,
		"provider_transaction_id",
		providerTransactionID,
		"error",
		closeErr,
	)
	if errors.Is(closeErr, apperr.ErrPaymentConflict) {
		return
	}
	if enqueueErr := s.repository.EnqueueProviderClose(ctx, paymentNo, providerTransactionID); enqueueErr != nil {
		slog.ErrorContext(
			ctx,
			"enqueue provider close after local conflict",
			"payment_no",
			paymentNo,
			"provider_transaction_id",
			providerTransactionID,
			"error",
			enqueueErr,
		)
	}
}
