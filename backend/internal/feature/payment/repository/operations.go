package repository

import (
	"context"

	"pinshaoshao/internal/feature/payment/apperr"
)

func (r *PaymentRepository) RetryRefundForPayment(
	ctx context.Context,
	paymentNo string,
) error {
	if r.refunds == nil {
		return apperr.ErrInternalServer
	}
	return r.refunds.RetryFailedForPayment(ctx, paymentNo)
}
