package application

import (
	"context"
	"fmt"
	"time"

	"pinshaoshao/internal/feature/payment/domain"
)

type DeadDuplicateRefund struct {
	EventID               int64
	PaymentNo             string
	RefundNo              string
	ProviderTransactionID string
	Attempts              int
	LastError             string
	DeadAt                time.Time
}

type OperationsRepository interface {
	ResumeReconciliation(ctx context.Context, paymentNo string) error
	RetryRefundForPayment(ctx context.Context, paymentNo string) error
	RetryDuplicateRefund(ctx context.Context, paymentNo string, eventID int64) error
	ListDeadDuplicateRefunds(ctx context.Context, page int, pageSize int) ([]DeadDuplicateRefund, int64, error)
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

func (service *OperationsService) ListDeadDuplicateRefunds(
	ctx context.Context,
	page int,
	pageSize int,
) ([]DeadDuplicateRefund, int64, error) {
	if page < 1 || page > 1_000_000 || pageSize < 1 || pageSize > 100 {
		return nil, 0, domain.ErrInvalidDeadRefundListQuery
	}
	return service.repository.ListDeadDuplicateRefunds(ctx, page, pageSize)
}
