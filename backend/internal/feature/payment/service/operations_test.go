package service_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"pinshaoshao/internal/feature/payment/apperr"
	"pinshaoshao/internal/feature/payment/service"
)

type operationsRepositoryStub struct {
	resumedPaymentNo string
	retriedPaymentNo string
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

func TestOperationsServiceNormalizesPaymentNo(t *testing.T) {
	repository := &operationsRepositoryStub{}
	operations := service.NewOperationsService(repository)
	input := strings.ToUpper(testPaymentNo)

	if err := operations.RetryReconciliation(context.Background(), input); err != nil {
		t.Fatalf("retry reconciliation: %v", err)
	}
	if err := operations.RetryRefund(context.Background(), input); err != nil {
		t.Fatalf("retry refund: %v", err)
	}
	if repository.resumedPaymentNo != testPaymentNo || repository.retriedPaymentNo != testPaymentNo {
		t.Fatalf("payment numbers = %q/%q", repository.resumedPaymentNo, repository.retriedPaymentNo)
	}
}

func TestOperationsServiceRejectsInvalidPaymentNo(t *testing.T) {
	operations := service.NewOperationsService(&operationsRepositoryStub{})

	if err := operations.RetryReconciliation(context.Background(), "invalid"); !errors.Is(err, apperr.ErrInvalidPaymentNo) {
		t.Fatalf("reconciliation error = %v, want %v", err, apperr.ErrInvalidPaymentNo)
	}
	if err := operations.RetryRefund(context.Background(), "invalid"); !errors.Is(err, apperr.ErrInvalidPaymentNo) {
		t.Fatalf("refund error = %v, want %v", err, apperr.ErrInvalidPaymentNo)
	}
}
