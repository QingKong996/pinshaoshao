package application_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"pinshaoshao/internal/feature/payment/application"
	"pinshaoshao/internal/feature/payment/domain"
)

type operationsRepositoryStub struct {
	resumedPaymentNo   string
	retriedPaymentNo   string
	duplicatePaymentNo string
	duplicateEventID   int64
}

func (s *operationsRepositoryStub) ResumeReconciliation(
	_ context.Context,
	paymentNo string,
) error {
	s.resumedPaymentNo = paymentNo
	return nil
}

func (s *operationsRepositoryStub) RetryRefundForPayment(
	_ context.Context,
	paymentNo string,
) error {
	s.retriedPaymentNo = paymentNo
	return nil
}

func (s *operationsRepositoryStub) RetryDuplicateRefund(_ context.Context, paymentNo string, eventID int64) error {
	s.duplicatePaymentNo = paymentNo
	s.duplicateEventID = eventID
	return nil
}

func TestOperationsServiceNormalizesPaymentNo(t *testing.T) {
	repository := &operationsRepositoryStub{}
	operations := application.NewOperationsService(repository)
	input := strings.ToUpper(testPaymentNo)

	if err := operations.RetryReconciliation(context.Background(), input); err != nil {
		t.Fatalf("retry reconciliation: %v", err)
	}
	if err := operations.RetryRefund(context.Background(), input); err != nil {
		t.Fatalf("retry refund: %v", err)
	}
	if err := operations.RetryDuplicateRefund(context.Background(), input, 42); err != nil {
		t.Fatalf("retry duplicate refund: %v", err)
	}
	if repository.resumedPaymentNo != testPaymentNo || repository.retriedPaymentNo != testPaymentNo {
		t.Fatalf("payment numbers = %q/%q", repository.resumedPaymentNo, repository.retriedPaymentNo)
	}
	if repository.duplicatePaymentNo != testPaymentNo || repository.duplicateEventID != 42 {
		t.Fatalf("duplicate refund target = %q/%d", repository.duplicatePaymentNo, repository.duplicateEventID)
	}
}

func TestOperationsServiceRejectsInvalidPaymentNo(t *testing.T) {
	operations := application.NewOperationsService(&operationsRepositoryStub{})

	if err := operations.RetryReconciliation(context.Background(), "invalid"); !errors.Is(err, domain.ErrInvalidPaymentNo) {
		t.Fatalf("reconciliation error = %v, want %v", err, domain.ErrInvalidPaymentNo)
	}
	if err := operations.RetryRefund(context.Background(), "invalid"); !errors.Is(err, domain.ErrInvalidPaymentNo) {
		t.Fatalf("refund error = %v, want %v", err, domain.ErrInvalidPaymentNo)
	}
}
