package application

import (
	"context"
	"errors"
	"fmt"
	"time"

	cancelport "pinshaoshao/internal/coordination/cancellation/port"
	"pinshaoshao/internal/feature/order/application/paymentport"
	"pinshaoshao/internal/feature/payment/domain"

	"github.com/google/uuid"
)

func (s *PaymentService) Create(
	ctx context.Context,
	userID int,
	orderID int,
) (*domain.Payment, bool, error) {
	if orderID <= 0 {
		return nil, false, domain.ErrInvalidOrderID
	}
	if s.orders == nil || s.txManager == nil {
		return nil, false, domain.ErrInternalServer
	}

	var (
		payment *domain.Payment
		created bool
	)
	err := s.txManager.WithinTx(ctx, func(ctx context.Context) error {
		target, err := s.orders.LockForPayment(ctx, userID, orderID)
		if err != nil {
			return mapOrderError(err)
		}
		existing, err := s.repository.GetByOrderForUpdate(ctx, orderID)
		if err == nil {
			existing.OrderExpiresAt = target.ExpiresAt
			payment = existing
			return nil
		}
		if !errors.Is(err, domain.ErrPaymentNotFound) {
			return err
		}
		if target.Expired || target.Status != paymentport.OrderStatusPendingPayment {
			return domain.ErrOrderNotPayable
		}
		payment, err = s.repository.CreatePending(
			ctx,
			uuid.NewString(),
			orderID,
			target.TotalAmountCents,
		)
		if err != nil {
			return err
		}
		payment.OrderExpiresAt = target.ExpiresAt
		created = true
		return nil
	})
	if err != nil {
		return nil, false, fmt.Errorf("service.CreatePayment: %w", err)
	}
	return payment, created, nil
}

func (s *PaymentService) Get(
	ctx context.Context,
	userID int,
	paymentNo string,
) (*domain.Payment, error) {
	normalized, err := parsePaymentNo(paymentNo)
	if err != nil {
		return nil, err
	}

	payment, err := s.repository.GetForUser(ctx, userID, normalized)
	if err != nil {
		return nil, fmt.Errorf("service.GetPayment: %w", err)
	}
	return payment, nil
}

func (s *PaymentService) GetForOrder(
	ctx context.Context,
	userID int,
	orderID int,
) (*domain.Payment, error) {
	if orderID <= 0 {
		return nil, domain.ErrInvalidOrderID
	}

	payment, err := s.repository.GetForOrder(ctx, userID, orderID)
	if err != nil {
		return nil, fmt.Errorf("service.GetOrderPayment: %w", err)
	}
	return payment, nil
}

func (s *PaymentService) Pay(
	ctx context.Context,
	userID int,
	paymentNo string,
) (*PaymentSession, error) {
	normalized, err := parsePaymentNo(paymentNo)
	if err != nil {
		return nil, err
	}

	payment, err := s.lockPaymentForProvider(ctx, userID, normalized)
	if err != nil {
		return nil, fmt.Errorf("service.PayPayment: %w", err)
	}
	if payment.Status == domain.PaymentStatusSucceeded {
		return &PaymentSession{Payment: payment}, nil
	}

	result, err := s.openProviderSession(ctx, payment)
	if err != nil {
		return nil, fmt.Errorf("service.PayPayment: %w", err)
	}
	if err := validateProviderResult(payment, result); err != nil {
		return nil, fmt.Errorf("service.PayPayment: %w", err)
	}
	if payment.ProviderTransactionID == nil &&
		result.Status == providerPendingStatus &&
		(result.ExpiresAt.IsZero() || result.ExpiresAt.After(payment.OrderExpiresAt)) {
		s.closeOrphanProviderPayment(ctx, normalized, result.PaymentNo)
		return nil, fmt.Errorf("service.PayPayment: %w", domain.ErrOrderNotPayable)
	}

	switch result.Status {
	case providerPaidStatus:
		settled, err := s.settleProviderResult(ctx, payment.PaymentNo, result)
		if err != nil {
			return nil, fmt.Errorf("service.PayPayment: %w", err)
		}
		return &PaymentSession{Payment: settled}, nil
	case providerClosedStatus:
		if _, err := s.handleProviderClosed(
			ctx,
			userID,
			payment.OrderID,
			normalized,
			result.PaymentNo,
		); err != nil {
			return nil, fmt.Errorf("service.PayPayment: %w", err)
		}
		return nil, fmt.Errorf("service.PayPayment: %w", domain.ErrPaymentClosed)
	}

	if err := s.repository.SetProviderTransaction(ctx, normalized, result.PaymentNo); err != nil {
		if errors.Is(err, domain.ErrPaymentConflict) ||
			errors.Is(err, domain.ErrPaymentClosed) {
			s.closeOrphanProviderPayment(ctx, normalized, result.PaymentNo)
		}
		return nil, fmt.Errorf("service.PayPayment: %w", err)
	}
	updated, err := s.repository.GetForUser(ctx, userID, normalized)
	if err != nil {
		return nil, fmt.Errorf("service.PayPayment: %w", err)
	}
	updated.OrderExpiresAt = payment.OrderExpiresAt
	return &PaymentSession{
		Payment:     updated,
		CheckoutURL: result.CheckoutURL,
	}, nil
}

func (s *PaymentService) openProviderSession(
	ctx context.Context,
	payment *domain.Payment,
) (*ProviderPaymentResult, error) {
	remaining := time.Until(payment.OrderExpiresAt)
	if remaining <= 0 {
		return nil, domain.ErrOrderNotPayable
	}
	if payment.ProviderTransactionID != nil {
		return s.gateway.GetPayment(ctx, *payment.ProviderTransactionID)
	}
	if remaining < minProviderPaymentTTL {
		if payment.ProviderCreateAttemptedAt == nil {
			return nil, domain.ErrOrderNotPayable
		}
		result, err := s.gateway.GetPaymentByMerchantNo(ctx, payment.PaymentNo)
		if errors.Is(err, domain.ErrPaymentProviderNotFound) {
			return nil, domain.ErrOrderNotPayable
		}
		return result, err
	}
	return s.gateway.CreatePayment(ctx, ProviderPaymentRequest{
		MerchantOrderNo: payment.PaymentNo,
		AmountCents:     payment.AmountCents,
		Currency:        domain.CurrencyCNY,
		Subject:         fmt.Sprintf("Order #%d", payment.OrderID),
		NotifyURL:       s.notifyURL,
		ReturnURL:       s.returnURL(payment.OrderID),
		ExpiresIn:       remaining,
		ExpiresAt:       payment.OrderExpiresAt,
	})
}

func (s *PaymentService) lockPaymentForProvider(
	ctx context.Context,
	userID int,
	paymentNo string,
) (*domain.Payment, error) {
	if s.orders == nil || s.txManager == nil {
		return nil, domain.ErrInternalServer
	}

	var result *domain.Payment
	err := s.txManager.WithinTx(ctx, func(ctx context.Context) error {
		payment, err := s.repository.GetByPaymentNo(ctx, paymentNo, false)
		if err != nil {
			return err
		}
		target, err := s.orders.LockForPayment(ctx, userID, payment.OrderID)
		if err != nil {
			return mapOrderError(err)
		}
		payment, err = s.repository.GetByPaymentNo(ctx, paymentNo, true)
		if err != nil {
			return err
		}

		switch payment.Status {
		case domain.PaymentStatusSucceeded:
			if err := s.repository.AttachRefund(ctx, payment); err != nil {
				return err
			}
			result = payment
			return nil
		case domain.PaymentStatusClosed:
			return domain.ErrPaymentClosed
		}
		switch target.Status {
		case paymentport.OrderStatusPendingPayment:
			if target.Expired {
				return domain.ErrOrderNotPayable
			}
			payment.OrderExpiresAt = target.ExpiresAt
		case paymentport.OrderStatusPaid:
			return domain.ErrPaymentConflict
		default:
			return domain.ErrOrderNotPayable
		}
		if payment.ProviderCreateAttemptedAt == nil && payment.ProviderTransactionID == nil {
			if time.Until(payment.OrderExpiresAt) < minProviderPaymentTTL {
				return domain.ErrOrderNotPayable
			}
			if err := s.repository.MarkProviderCreateAttempted(
				ctx,
				payment.ID,
				time.Now().Add(providerCreateRetryDelay),
			); err != nil {
				return err
			}
		}
		result = payment
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func (s *PaymentService) Close(
	ctx context.Context,
	userID int,
	paymentNo string,
) (*domain.Payment, error) {
	normalized, err := parsePaymentNo(paymentNo)
	if err != nil {
		return nil, err
	}

	payment, err := s.repository.GetForUser(ctx, userID, normalized)
	if err != nil {
		return nil, fmt.Errorf("service.ClosePayment: %w", err)
	}
	if payment.Status == domain.PaymentStatusSucceeded {
		return nil, fmt.Errorf("service.ClosePayment: %w", domain.ErrPaymentConflict)
	}

	if s.orderCanceller == nil {
		return nil, fmt.Errorf("service.ClosePayment: %w", domain.ErrInternalServer)
	}
	if err := s.orderCanceller.CancelForPayment(ctx, userID, payment.OrderID); err != nil {
		switch {
		case errors.Is(err, cancelport.ErrOrderCannotCancel):
			return nil, fmt.Errorf("service.ClosePayment: %w", domain.ErrPaymentConflict)
		case errors.Is(err, cancelport.ErrPaymentProviderUnavailable):
			return nil, fmt.Errorf("service.ClosePayment: %w: %w", domain.ErrPaymentProviderUnavailable, err)
		default:
			return nil, fmt.Errorf("service.ClosePayment: %w", err)
		}
	}

	closed, err := s.repository.GetForUser(ctx, userID, normalized)
	if err != nil {
		return nil, fmt.Errorf("service.ClosePayment: %w", err)
	}
	return closed, nil
}

func (s *PaymentService) returnURL(orderID int) string {
	if s.returnURLBase == "" {
		return ""
	}
	return fmt.Sprintf("%s/orders/%d", s.returnURLBase, orderID)
}
