package application

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"pinshaoshao/internal/feature/payment/domain"
)

const (
	refundLease          = 2 * time.Minute
	refundTimeout        = 5 * time.Second
	refundBaseWait       = 2 * time.Second
	refundFastMaxWait    = 5 * time.Minute
	refundSlowWait       = 30 * time.Minute
	refundAlertThreshold = 5
	refundMaxAttempts    = 10
)

type RefundRepository interface {
	ClaimDue(ctx context.Context, lease time.Duration) (*domain.Refund, error)
	Reschedule(ctx context.Context, refundNo string, claimedUntil time.Time, nextAt time.Time, lastError string, stop bool) (bool, error)
	MarkSucceeded(
		ctx context.Context,
		refundNo string,
		providerRefundNo string,
		refundedAt time.Time,
	) error
	MarkFailed(ctx context.Context, refundNo string, claimedUntil time.Time, cause string) (bool, error)
}

type RefundGateway interface {
	RefundPayment(
		ctx context.Context,
		providerPaymentNo string,
		input ProviderRefundRequest,
	) (*ProviderRefundResult, error)
}

type RefundProcessor struct {
	repository RefundRepository
	gateway    RefundGateway
}

func NewRefundProcessor(
	repository RefundRepository,
	gateway RefundGateway,
) *RefundProcessor {
	return &RefundProcessor{
		repository: repository,
		gateway:    gateway,
	}
}

func (p *RefundProcessor) ProcessDue(ctx context.Context, limit int) error {
	var errs []error
	for processed := 0; processed < limit; processed++ {
		if ctx.Err() != nil {
			errs = append(errs, ctx.Err())
			break
		}
		refund, err := p.repository.ClaimDue(ctx, refundLease)
		if err != nil {
			errs = append(errs, fmt.Errorf("service.ProcessDueRefunds: %w", err))
			break
		}
		if refund == nil {
			break
		}
		if err := p.processRefund(ctx, refund); err != nil {
			errs = append(errs, fmt.Errorf("refund %s: %w", refund.RefundNo, err))
		}
	}
	return errors.Join(errs...)
}

func (p *RefundProcessor) processRefund(ctx context.Context, refund *domain.Refund) error {
	if refund.Status != domain.RefundStatusPending {
		return nil
	}
	if refund.ProviderTransactionID == nil ||
		strings.TrimSpace(*refund.ProviderTransactionID) == "" {
		return p.markPermanentFailure(ctx, refund, errors.New("payment has no provider transaction"))
	}
	if p.gateway == nil {
		return p.rescheduleFailure(ctx, refund, domain.ErrInternalServer)
	}

	reqCtx, cancel := context.WithTimeout(ctx, refundTimeout)
	result, err := p.gateway.RefundPayment(
		reqCtx,
		*refund.ProviderTransactionID,
		ProviderRefundRequest{
			RefundNo:     refund.RefundNo,
			AmountCents:  refund.AmountCents,
			Reason:       refund.Reason,
			Currency:     domain.CurrencyCNY,
			MerchantNo:   refund.PaymentNo,
			ProviderTxID: *refund.ProviderTransactionID,
		},
	)
	cancel()
	if err != nil {
		if errors.Is(err, domain.ErrPaymentConflict) {
			return p.markPermanentFailure(ctx, refund, err)
		}
		return p.rescheduleFailure(ctx, refund, err)
	}
	if result == nil ||
		result.RefundNo != refund.RefundNo ||
		result.AmountCents != refund.AmountCents ||
		result.Status != "succeeded" ||
		strings.TrimSpace(result.ProviderRefundNo) == "" ||
		result.RefundedAt.IsZero() {
		return p.rescheduleFailure(ctx, refund, domain.ErrPaymentProviderInvalid)
	}

	if err := p.repository.MarkSucceeded(
		ctx,
		refund.RefundNo,
		result.ProviderRefundNo,
		result.RefundedAt.UTC(),
	); err != nil {
		return p.rescheduleFailure(ctx, refund, err)
	}
	return nil
}

func (p *RefundProcessor) markPermanentFailure(
	ctx context.Context,
	refund *domain.Refund,
	cause error,
) error {
	recorded, err := p.repository.MarkFailed(ctx, refund.RefundNo, refund.NextAttemptAt, cause.Error())
	if err != nil {
		return errors.Join(cause, fmt.Errorf("mark refund failed: %w", err))
	}
	if !recorded {
		return cause
	}
	slog.ErrorContext(
		ctx,
		"refund failed permanently",
		"alert",
		"refund_failed_permanent",
		"refund_no",
		refund.RefundNo,
		"payment_no",
		refund.PaymentNo,
		"attempts",
		refund.Attempts,
		"error",
		cause,
	)
	return cause
}

func (p *RefundProcessor) rescheduleFailure(
	ctx context.Context,
	refund *domain.Refund,
	cause error,
) error {
	if ctx.Err() != nil {
		return cause
	}
	stop := refund.Attempts >= refundMaxAttempts
	nextAt := time.Now().Add(refundBackoff(refund.Attempts))
	recorded, err := p.repository.Reschedule(ctx, refund.RefundNo, refund.NextAttemptAt, nextAt, cause.Error(), stop)
	if err != nil {
		return errors.Join(cause, fmt.Errorf("reschedule refund: %w", err))
	}
	if recorded && stop {
		slog.ErrorContext(ctx, "refund needs review", "alert", "refund_retry_stopped",
			"refund_no", refund.RefundNo, "payment_no", refund.PaymentNo, "attempts", refund.Attempts, "error", cause)
	} else if recorded && refund.Attempts == refundAlertThreshold {
		slog.ErrorContext(
			ctx,
			"refund failing repeatedly",
			"alert",
			"refund_degraded",
			"refund_no",
			refund.RefundNo,
			"payment_no",
			refund.PaymentNo,
			"attempts",
			refund.Attempts,
			"error",
			cause,
		)
	}
	return cause
}

func refundBackoff(attempts int) time.Duration {
	if attempts < 1 {
		attempts = 1
	}
	if attempts > refundAlertThreshold {
		return refundSlowWait
	}
	delay := refundBaseWait
	for step := 1; step < attempts; step++ {
		if delay >= refundFastMaxWait {
			return refundFastMaxWait
		}
		delay *= 2
	}
	if delay > refundFastMaxWait {
		return refundFastMaxWait
	}
	return delay
}
