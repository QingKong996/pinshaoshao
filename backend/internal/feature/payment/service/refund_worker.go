package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"pinshaoshao/internal/feature/payment/apperr"
	"pinshaoshao/internal/feature/payment/model"
)

const (
	defaultRefundInterval = 2 * time.Second
	defaultRefundBatch    = 50
	refundLease           = 2 * time.Minute
	refundTimeout         = 5 * time.Second
	refundBaseWait        = 2 * time.Second
	refundFastMaxWait     = 5 * time.Minute
	refundSlowWait        = 30 * time.Minute
	refundAlertThreshold  = 5
)

type RefundRepository interface {
	ClaimDue(ctx context.Context, lease time.Duration) (*model.Refund, error)
	Reschedule(ctx context.Context, refundNo string, nextAt time.Time, lastError string) error
	MarkSucceeded(
		ctx context.Context,
		refundNo string,
		providerRefundNo string,
		refundedAt time.Time,
	) error
	MarkFailed(ctx context.Context, refundNo string, cause string) error
}

type RefundGateway interface {
	RefundPayment(
		ctx context.Context,
		providerPaymentNo string,
		input model.ProviderRefundRequest,
	) (*model.ProviderRefundResult, error)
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

func (p *RefundProcessor) processRefund(ctx context.Context, refund *model.Refund) error {
	if refund.Status != model.RefundStatusPending {
		return nil
	}
	if refund.ProviderTransactionID == nil ||
		strings.TrimSpace(*refund.ProviderTransactionID) == "" {
		return p.markPermanentFailure(ctx, refund, errors.New("payment has no provider transaction"))
	}
	if p.gateway == nil {
		return p.rescheduleFailure(ctx, refund, apperr.ErrInternalServer)
	}

	reqCtx, cancel := context.WithTimeout(ctx, refundTimeout)
	result, err := p.gateway.RefundPayment(
		reqCtx,
		*refund.ProviderTransactionID,
		model.ProviderRefundRequest{
			RefundNo:     refund.RefundNo,
			AmountCents:  refund.AmountCents,
			Reason:       refund.Reason,
			Currency:     model.CurrencyCNY,
			MerchantNo:   refund.PaymentNo,
			ProviderTxID: *refund.ProviderTransactionID,
		},
	)
	cancel()
	if err != nil {
		if errors.Is(err, apperr.ErrPaymentConflict) {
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
		return p.rescheduleFailure(ctx, refund, apperr.ErrPaymentProviderInvalid)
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
	refund *model.Refund,
	cause error,
) error {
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
	if markErr := p.repository.MarkFailed(ctx, refund.RefundNo, cause.Error()); markErr != nil {
		return errors.Join(cause, fmt.Errorf("mark refund failed: %w", markErr))
	}
	return cause
}

func (p *RefundProcessor) rescheduleFailure(
	ctx context.Context,
	refund *model.Refund,
	cause error,
) error {
	if refund.Attempts >= refundAlertThreshold {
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
	nextAt := time.Now().Add(refundBackoff(refund.Attempts))
	if rescheduleErr := p.repository.Reschedule(ctx, refund.RefundNo, nextAt, cause.Error()); rescheduleErr != nil {
		return errors.Join(cause, fmt.Errorf("reschedule refund: %w", rescheduleErr))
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

type RefundWorker struct {
	processor RefundDueProcessor
	interval  time.Duration
	batch     int

	cancel context.CancelFunc
	done   chan struct{}
	once   sync.Once
}

type RefundDueProcessor interface {
	ProcessDue(ctx context.Context, limit int) error
}

func NewRefundWorker(
	processor RefundDueProcessor,
	interval time.Duration,
	batch int,
) *RefundWorker {
	if interval <= 0 {
		interval = defaultRefundInterval
	}
	if batch <= 0 {
		batch = defaultRefundBatch
	}
	return &RefundWorker{
		processor: processor,
		interval:  interval,
		batch:     batch,
	}
}

func (w *RefundWorker) Start(parent context.Context) {
	if w == nil || w.processor == nil || w.cancel != nil {
		return
	}
	ctx, cancel := context.WithCancel(parent)
	w.cancel = cancel
	w.done = make(chan struct{})
	go func() {
		defer close(w.done)
		w.run(ctx)
	}()
}

func (w *RefundWorker) Stop() {
	if w == nil || w.cancel == nil {
		return
	}
	w.once.Do(func() {
		w.cancel()
		<-w.done
	})
}

func (w *RefundWorker) run(ctx context.Context) {
	w.process(ctx)

	ticker := time.NewTicker(w.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w.process(ctx)
		}
	}
}

func (w *RefundWorker) process(ctx context.Context) {
	if err := w.processor.ProcessDue(ctx, w.batch); err != nil {
		slog.ErrorContext(ctx, "process due refunds", "error", err)
	}
}
