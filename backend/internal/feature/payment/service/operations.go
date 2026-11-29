package service

import (
	"context"
	"fmt"
)

type OperationsRepository interface {
	ResumeReconciliation(ctx context.Context, paymentNo string) error
	RetryRefundForPayment(ctx context.Context, paymentNo string) error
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
