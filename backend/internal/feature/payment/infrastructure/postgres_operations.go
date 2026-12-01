package infrastructure

import (
	"context"
	"errors"

	"pinshaoshao/internal/feature/payment/domain"
	"pinshaoshao/internal/outbox"
)

func (r *PaymentRepository) RetryRefundForPayment(
	ctx context.Context,
	paymentNo string,
) error {
	if r.refunds == nil {
		return domain.ErrInternalServer
	}
	return r.refunds.RetryFailedForPayment(ctx, paymentNo)
}

func (r *PaymentRepository) RetryDuplicateRefund(ctx context.Context, paymentNo string, eventID int64) error {
	if r.outbox == nil {
		return domain.ErrInternalServer
	}
	payment, err := r.GetByPaymentNo(ctx, paymentNo, false)
	if err != nil {
		return err
	}
	err = r.outbox.RetryDead(ctx, eventID, outbox.TopicPaymentRefundDuplicate, payment.ID)
	switch {
	case errors.Is(err, outbox.ErrEventNotFound):
		return domain.ErrRefundNotFound
	case errors.Is(err, outbox.ErrEventNotRetryable):
		return domain.ErrPaymentConflict
	default:
		return err
	}
}
