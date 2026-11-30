package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"pinshaoshao/internal/feature/order/paymentport"
	"pinshaoshao/internal/feature/payment/apperr"
	"pinshaoshao/internal/feature/payment/model"

	"github.com/google/uuid"
)

func (s *PaymentService) HandlePaidCallback(
	ctx context.Context,
	request model.PaidCallback,
) (*model.Payment, error) {
	if _, err := parseUUID(request.EventID); err != nil {
		return nil, fmt.Errorf("service.HandlePaidCallback: %w", apperr.ErrInvalidCallback)
	}
	if request.EventType != eventTypePaymentPaid {
		return nil, fmt.Errorf("service.HandlePaidCallback: %w", apperr.ErrInvalidCallback)
	}
	if _, err := parseUUID(request.ProviderTransactionID); err != nil {
		return nil, fmt.Errorf("service.HandlePaidCallback: %w", apperr.ErrInvalidCallback)
	}
	paymentNo, err := parseUUID(request.PaymentNo)
	if err != nil {
		return nil, fmt.Errorf("service.HandlePaidCallback: %w", apperr.ErrInvalidCallback)
	}
	if request.AmountCents <= 0 ||
		strings.ToUpper(strings.TrimSpace(request.Currency)) != model.CurrencyCNY ||
		request.PaidAt.IsZero() {
		return nil, fmt.Errorf("service.HandlePaidCallback: %w", apperr.ErrInvalidCallback)
	}
	request.PaymentNo = paymentNo
	request.ProviderTransactionID = strings.ToLower(strings.TrimSpace(request.ProviderTransactionID))
	request.PaidAt = request.PaidAt.UTC()

	payment, err := s.settlePaid(ctx, request)
	if err != nil {
		if errors.Is(err, apperr.ErrPaymentConflict) {
			slog.ErrorContext(
				ctx,
				"payment callback conflicts with stored payment",
				"alert",
				"payment_callback_conflict",
				"payment_no",
				request.PaymentNo,
				"provider_transaction_id",
				request.ProviderTransactionID,
				"amount_cents",
				request.AmountCents,
				"error",
				err,
			)
		}
		return nil, fmt.Errorf("service.HandlePaidCallback: %w", err)
	}
	if payment.ProviderTransactionID != nil &&
		*payment.ProviderTransactionID != request.ProviderTransactionID {
		slog.ErrorContext(
			ctx,
			"duplicate provider payment scheduled for refund",
			"alert",
			"payment_duplicate_refund_scheduled",
			"payment_no",
			request.PaymentNo,
			"settled_provider_transaction_id",
			*payment.ProviderTransactionID,
			"duplicate_provider_transaction_id",
			request.ProviderTransactionID,
		)
	}
	return payment, nil
}

func (s *PaymentService) settleProviderResult(
	ctx context.Context,
	paymentNo string,
	result *model.ProviderPaymentResult,
) (*model.Payment, error) {
	settled, err := s.settlePaid(ctx, model.PaidCallback{
		EventID:               uuid.NewString(),
		EventType:             eventTypePaymentPaid,
		ProviderTransactionID: result.PaymentNo,
		PaymentNo:             paymentNo,
		AmountCents:           result.AmountCents,
		Currency:              result.Currency,
		PaidAt:                result.PaidAt,
	})
	if err != nil {
		return nil, err
	}
	if err := s.repository.StopReconciliation(ctx, paymentNo, ""); err != nil {
		return settled, err
	}
	return settled, nil
}

func (s *PaymentService) handleProviderClosed(
	ctx context.Context,
	userID int,
	orderID int,
	paymentNo string,
	providerTransactionID string,
) (bool, error) {
	if err := s.repository.SetProviderTransaction(
		ctx,
		paymentNo,
		providerTransactionID,
	); err != nil && !errors.Is(err, apperr.ErrPaymentClosed) {
		return false, err
	}
	if s.orderCanceller == nil {
		return false, apperr.ErrInternalServer
	}
	changed, err := s.orderCanceller.CancelForClosedPayment(ctx, userID, orderID)
	if err != nil {
		return false, err
	}
	if err := s.repository.StopReconciliation(ctx, paymentNo, ""); err != nil {
		return changed, err
	}
	return changed, nil
}

func (s *PaymentService) settlePaid(
	ctx context.Context,
	request model.PaidCallback,
) (*model.Payment, error) {
	payment, err := s.settlePaidOnce(ctx, request)
	if err != nil {
		var expired *paymentport.OrderExpiredError
		if !errors.As(err, &expired) {
			return nil, err
		}
		if s.orderExpirer == nil {
			return nil, apperr.ErrInternalServer
		}
		if err := s.repository.PrepareLatePayment(
			ctx,
			request.PaymentNo,
			request.ProviderTransactionID,
		); err != nil {
			return nil, fmt.Errorf("prepare late payment: %w", err)
		}
		if err := s.orderExpirer.ExpireForLatePayment(ctx, expired.OrderID); err != nil {
			return nil, fmt.Errorf("expire order: %w", err)
		}
		payment, err = s.settlePaidOnce(ctx, request)
	}
	if err != nil {
		return nil, err
	}
	return payment, nil
}

func (s *PaymentService) settlePaidOnce(
	ctx context.Context,
	request model.PaidCallback,
) (*model.Payment, error) {
	if s.orders == nil || s.txManager == nil {
		return nil, apperr.ErrInternalServer
	}

	var result *model.Payment
	err := s.txManager.WithinTx(ctx, func(ctx context.Context) error {
		payment, err := s.repository.GetByPaymentNo(ctx, request.PaymentNo, false)
		if err != nil {
			return err
		}
		orderID := payment.OrderID
		orderStatus, err := s.orders.SettlePayment(ctx, orderID, request.PaidAt)
		if err != nil {
			return mapOrderError(err)
		}

		payment, err = s.repository.GetByPaymentNo(ctx, request.PaymentNo, true)
		if err != nil {
			return err
		}
		if payment.OrderID != orderID {
			return apperr.ErrPaymentConflict
		}
		if payment.AmountCents != request.AmountCents {
			return apperr.ErrPaymentConflict
		}
		if payment.Status == model.PaymentStatusSucceeded {
			if payment.ProviderTransactionID == nil {
				return apperr.ErrPaymentConflict
			}
			if *payment.ProviderTransactionID != request.ProviderTransactionID {
				if err := s.repository.EnqueueDuplicateRefund(
					ctx,
					model.NewDuplicateRefund(payment, request.ProviderTransactionID),
				); err != nil {
					return err
				}
				result = payment
				return nil
			}
		} else {
			if err := payment.MarkSucceeded(
				request.ProviderTransactionID,
				request.PaidAt,
			); err != nil {
				return err
			}
			if err := s.repository.SavePaid(ctx, payment); err != nil {
				return err
			}
		}

		if orderStatus == paymentport.OrderStatusCancelled {
			refund, err := s.repository.EnsureCancelledRefund(ctx, payment)
			if err != nil {
				return err
			}
			payment.Refund = refund
		}
		result = payment
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}
