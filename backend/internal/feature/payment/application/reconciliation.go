package application

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"pinshaoshao/internal/feature/order/application/paymentport"
	"pinshaoshao/internal/feature/payment/domain"
)

func (s *PaymentService) ReconcileOrder(
	ctx context.Context,
	userID int,
	orderID int,
) (bool, error) {
	if userID <= 0 || orderID <= 0 {
		return false, domain.ErrInvalidOrderID
	}

	target, err := s.repository.ClaimReconciliationForOrder(
		ctx,
		userID,
		orderID,
		reconciliationLease,
	)
	if err != nil {
		return false, fmt.Errorf("service.ReconcileOrder: %w", err)
	}
	if target == nil {
		return false, nil
	}
	changed, err := s.reconcileTarget(ctx, target)
	if err != nil {
		return changed, fmt.Errorf("service.ReconcileOrder: %w", err)
	}
	return changed, nil
}

func (s *PaymentService) ReconcileDue(ctx context.Context, limit int) error {
	var errs []error
	for processed := 0; processed < limit; processed++ {
		if ctx.Err() != nil {
			errs = append(errs, ctx.Err())
			break
		}
		target, err := s.repository.ClaimDueReconciliation(ctx, reconciliationLease)
		if err != nil {
			errs = append(errs, fmt.Errorf("service.ReconcileDue: %w", err))
			break
		}
		if target == nil {
			break
		}
		if _, err := s.reconcileTarget(ctx, target); err != nil {
			errs = append(errs, fmt.Errorf("payment %s: %w", target.PaymentNo, err))
		}
	}
	return errors.Join(errs...)
}

func (s *PaymentService) reconcileTarget(
	ctx context.Context,
	target *ReconciliationTarget,
) (bool, error) {
	if s.gateway == nil {
		return false, domain.ErrInternalServer
	}

	queryCtx, cancel := context.WithTimeout(ctx, reconciliationTimeout)
	var (
		result *ProviderPaymentResult
		err    error
	)
	if target.ProviderTransactionID != "" {
		result, err = s.gateway.GetPayment(queryCtx, target.ProviderTransactionID)
	} else {
		result, err = s.gateway.GetPaymentByMerchantNo(queryCtx, target.PaymentNo)
	}
	cancel()
	if err != nil {
		if target.ProviderTransactionID == "" && errors.Is(err, domain.ErrPaymentProviderNotFound) {
			return s.handleUncreatedProviderPayment(ctx, target)
		}
		return false, s.recordReconciliationFailure(ctx, target, err)
	}
	if err := validateProviderLookupResult(
		target.PaymentNo,
		target.ProviderTransactionID,
		target.AmountCents,
		result,
	); err != nil {
		return false, s.recordReconciliationFailure(ctx, target, err)
	}

	switch result.Status {
	case providerPaidStatus:
		if _, err := s.settleProviderResult(ctx, target.PaymentNo, result); err != nil {
			return false, s.recordReconciliationFailure(ctx, target, err)
		}
		return true, nil
	case providerPendingStatus:
		if target.ProviderTransactionID == "" {
			if err := s.repository.SetProviderTransaction(ctx, target.PaymentNo, result.PaymentNo); err != nil &&
				!errors.Is(err, domain.ErrPaymentClosed) {
				return false, s.recordReconciliationFailure(ctx, target, err)
			}
		}
		if target.Status == domain.PaymentStatusClosed {
			return s.closePendingProviderAfterLocalClose(ctx, target, result.PaymentNo)
		}
		nextAt := time.Now().Add(reconciliationBackoff(target.Attempts))
		if err := s.repository.RescheduleReconciliation(
			ctx,
			target.PaymentNo,
			nextAt,
			"",
		); err != nil {
			return false, err
		}
		return false, nil
	case providerClosedStatus:
		changed, err := s.handleProviderClosed(
			ctx,
			target.UserID,
			target.OrderID,
			target.PaymentNo,
			result.PaymentNo,
		)
		if err != nil {
			return false, s.recordReconciliationFailure(ctx, target, err)
		}
		return changed, nil
	default:
		return false, s.recordReconciliationFailure(ctx, target, domain.ErrPaymentProviderInvalid)
	}
}

func (s *PaymentService) handleUncreatedProviderPayment(
	ctx context.Context,
	target *ReconciliationTarget,
) (bool, error) {
	if target.OrderStatus == string(paymentport.OrderStatusCancelled) &&
		(target.ProviderCreateAttemptedAt == nil ||
			time.Since(*target.ProviderCreateAttemptedAt) >= inFlightCreateGrace) {
		return false, s.recordReconciliationFailure(
			ctx,
			target,
			domain.ErrPaymentProviderNotFound,
		)
	}
	nextAt := time.Now().Add(reconciliationBackoff(target.Attempts))
	if err := s.repository.RescheduleReconciliation(ctx, target.PaymentNo, nextAt, ""); err != nil {
		return false, err
	}
	return false, nil
}

func (s *PaymentService) closePendingProviderAfterLocalClose(
	ctx context.Context,
	target *ReconciliationTarget,
	providerTransactionID string,
) (bool, error) {
	closeCtx, cancel := context.WithTimeout(ctx, reconciliationTimeout)
	err := s.gateway.ClosePayment(closeCtx, providerTransactionID)
	cancel()
	switch {
	case err == nil:
		changed, closeErr := s.handleProviderClosed(
			ctx,
			target.UserID,
			target.OrderID,
			target.PaymentNo,
			providerTransactionID,
		)
		if closeErr != nil {
			return false, s.recordReconciliationFailure(ctx, target, closeErr)
		}
		return changed, nil
	default:
		return false, s.recordReconciliationFailure(ctx, target, err)
	}
}

func (s *PaymentService) recordReconciliationFailure(
	ctx context.Context,
	target *ReconciliationTarget,
	reconciliationErr error,
) error {
	var recordErr error
	manualRetry := target.ManualRetry &&
		target.Attempts <= reconciliationAlertThreshold
	switch {
	case isMissingLocalRecordError(reconciliationErr):
		recordErr = s.repository.StopReconciliation(
			ctx,
			target.PaymentNo,
			reconciliationErr.Error(),
		)
	case !manualRetry &&
		!target.CreatedAt.IsZero() &&
		time.Since(target.CreatedAt) >= reconciliationMaxAge:
		slog.ErrorContext(
			ctx,
			"payment reconciliation stopped after max age",
			"alert",
			"payment_reconciliation_stopped",
			"payment_no",
			target.PaymentNo,
			"order_id",
			target.OrderID,
			"attempts",
			target.Attempts,
			"error",
			reconciliationErr,
		)
		recordErr = s.repository.StopReconciliation(
			ctx,
			target.PaymentNo,
			reconciliationErr.Error(),
		)
	default:
		if target.Attempts >= reconciliationAlertThreshold {
			slog.ErrorContext(
				ctx,
				"payment reconciliation failing repeatedly",
				"alert",
				"payment_reconciliation_degraded",
				"payment_no",
				target.PaymentNo,
				"order_id",
				target.OrderID,
				"attempts",
				target.Attempts,
				"error",
				reconciliationErr,
			)
		}
		recordErr = s.repository.RescheduleReconciliation(
			ctx,
			target.PaymentNo,
			time.Now().Add(reconciliationBackoff(target.Attempts)),
			reconciliationErr.Error(),
		)
	}
	if recordErr != nil {
		return errors.Join(
			reconciliationErr,
			fmt.Errorf("record reconciliation failure: %w", recordErr),
		)
	}
	return reconciliationErr
}

func reconciliationBackoff(attempts int) time.Duration {
	if attempts < 1 {
		attempts = 1
	}
	if attempts > reconciliationAlertThreshold {
		return reconciliationSlowWait
	}
	delay := reconciliationBaseWait
	for step := 1; step < attempts; step++ {
		if delay >= reconciliationFastMaxWait {
			return reconciliationFastMaxWait
		}
		delay *= 2
	}
	if delay > reconciliationFastMaxWait {
		return reconciliationFastMaxWait
	}
	return delay
}
