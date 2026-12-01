package application

import (
	"context"
	"fmt"

	"pinshaoshao/internal/feature/payment/domain"
)

type OperationsRepository interface {
	ResumeReconciliation(ctx context.Context, paymentNo string) error
	RetryRefundForPayment(ctx context.Context, paymentNo string) error
	RetryDuplicateRefund(ctx context.Context, paymentNo string, eventID int64) error
}

type OperationsService struct {
	repository OperationsRepository
}

func NewOperationsService(repository OperationsRepository) *OperationsService {
	return &OperationsService{repository: repository}
}

func (s *OperationsService) RetryReconciliation(
	ctx context.Context,
	paymentNo string,
) error {
	normalized, err := parsePaymentNo(paymentNo)
	if err != nil {
		return err
	}
	if err := s.repository.ResumeReconciliation(ctx, normalized); err != nil {
		return fmt.Errorf("service.RetryReconciliation: %w", err)
	}
	return nil
}

func (s *OperationsService) RetryRefund(
	ctx context.Context,
	paymentNo string,
) error {
	normalized, err := parsePaymentNo(paymentNo)
	if err != nil {
		return err
	}
	if err := s.repository.RetryRefundForPayment(ctx, normalized); err != nil {
		return fmt.Errorf("service.RetryRefund: %w", err)
	}
	return nil
}

func (s *OperationsService) RetryDuplicateRefund(ctx context.Context, paymentNo string, eventID int64) error {
	normalized, err := parsePaymentNo(paymentNo)
	if err != nil {
		return err
	}
	if eventID <= 0 {
		return domain.ErrInvalidRefundEventID
	}
	if err := s.repository.RetryDuplicateRefund(ctx, normalized, eventID); err != nil {
		return fmt.Errorf("service.RetryDuplicateRefund: %w", err)
	}
	return nil
}
