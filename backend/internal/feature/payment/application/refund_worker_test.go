package application_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"pinshaoshao/internal/feature/payment/domain"

	"pinshaoshao/internal/feature/payment/application"
)

type refundRepositoryStub struct {
	due              []*domain.Refund
	claimErr         error
	succeededNo      string
	providerRefundNo string
	refundedAt       time.Time
	failedNo         string
	failedCause      string
	rescheduledNo    string
	rescheduledAt    time.Time
	rescheduledErr   string
	retryStopped     bool
}

func (s *refundRepositoryStub) ClaimDue(
	context.Context,
	time.Duration,
) (*domain.Refund, error) {
	if s.claimErr != nil {
		return nil, s.claimErr
	}
	if len(s.due) == 0 {
		return nil, nil
	}
	next := s.due[0]
	s.due = s.due[1:]
	return next, nil
}

func (s *refundRepositoryStub) Reschedule(
	_ context.Context,
	refundNo string,
	_ time.Time,
	nextAt time.Time,
	lastError string,
	stop bool,
) (bool, error) {
	s.rescheduledNo = refundNo
	s.rescheduledAt = nextAt
	s.rescheduledErr = lastError
	s.retryStopped = stop
	return true, nil
}

func (s *refundRepositoryStub) MarkSucceeded(
	_ context.Context,
	refundNo string,
	providerRefundNo string,
	refundedAt time.Time,
) error {
	s.succeededNo = refundNo
	s.providerRefundNo = providerRefundNo
	s.refundedAt = refundedAt
	return nil
}

func (s *refundRepositoryStub) MarkFailed(
	_ context.Context,
	refundNo string,
	_ time.Time,
	cause string,
) (bool, error) {
	s.failedNo = refundNo
	s.failedCause = cause
	return true, nil
}

type refundGatewayStub struct {
	result *application.ProviderRefundResult
	err    error
}

func (s *refundGatewayStub) RefundPayment(
	context.Context,
	string,
	application.ProviderRefundRequest,
) (*application.ProviderRefundResult, error) {
	return s.result, s.err
}

func TestRefundProcessorMarksSucceeded(t *testing.T) {
	refundedAt := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	repo := &refundRepositoryStub{
		due: []*domain.Refund{{
			RefundNo:              "refund-1",
			PaymentNo:             testPaymentNo,
			ProviderTransactionID: stringPointer(testProviderNo),
			AmountCents:           3998,
			Reason:                domain.RefundReasonOrderCancelled,
			Status:                domain.RefundStatusPending,
			Attempts:              1,
		}},
	}
	gateway := &refundGatewayStub{
		result: &application.ProviderRefundResult{
			RefundNo:         "refund-1",
			ProviderRefundNo: "provider-refund-1",
			Status:           "succeeded",
			AmountCents:      3998,
			RefundedAt:       refundedAt,
		},
	}
	processor := application.NewRefundProcessor(repo, gateway)

	if err := processor.ProcessDue(context.Background(), 10); err != nil {
		t.Fatalf("process due refunds: %v", err)
	}
	if repo.succeededNo != "refund-1" ||
		repo.providerRefundNo != "provider-refund-1" ||
		!repo.refundedAt.Equal(refundedAt) {
		t.Fatalf("succeeded = %q/%q/%s", repo.succeededNo, repo.providerRefundNo, repo.refundedAt)
	}
}

func TestRefundProcessorReschedulesRetryableAndInvalidProviderResults(t *testing.T) {
	cases := []struct {
		name    string
		gateway *refundGatewayStub
		wantErr error
	}{
		{
			name:    "provider unavailable",
			gateway: &refundGatewayStub{err: domain.ErrPaymentProviderUnavailable},
			wantErr: domain.ErrPaymentProviderUnavailable,
		},
		{
			name:    "provider not found",
			gateway: &refundGatewayStub{err: domain.ErrPaymentProviderNotFound},
			wantErr: domain.ErrPaymentProviderNotFound,
		},
		{
			name:    "provider decode error",
			gateway: &refundGatewayStub{err: domain.ErrPaymentProviderInvalid},
			wantErr: domain.ErrPaymentProviderInvalid,
		},
		{
			name: "mismatched 2xx result",
			gateway: &refundGatewayStub{result: &application.ProviderRefundResult{
				RefundNo:         "refund-1",
				ProviderRefundNo: "provider-refund-1",
				Status:           "succeeded",
				AmountCents:      1,
				RefundedAt:       time.Now().UTC(),
			}},
			wantErr: domain.ErrPaymentProviderInvalid,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &refundRepositoryStub{
				due: []*domain.Refund{{
					RefundNo:              "refund-1",
					PaymentNo:             testPaymentNo,
					ProviderTransactionID: stringPointer(testProviderNo),
					AmountCents:           3998,
					Reason:                domain.RefundReasonOrderCancelled,
					Status:                domain.RefundStatusPending,
					Attempts:              1,
				}},
			}
			processor := application.NewRefundProcessor(repo, tc.gateway)

			err := processor.ProcessDue(context.Background(), 10)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("error = %v, want %v", err, tc.wantErr)
			}
			if repo.failedNo != "" {
				t.Fatalf("refund was permanently failed: %q (%s)", repo.failedNo, repo.failedCause)
			}
			if repo.rescheduledNo != "refund-1" || repo.rescheduledErr == "" || !repo.rescheduledAt.After(time.Now()) {
				t.Fatalf("rescheduled = %q/%s/%q", repo.rescheduledNo, repo.rescheduledAt, repo.rescheduledErr)
			}
		})
	}
}

func TestRefundProcessorSlowsBackoffAfterAlertThreshold(t *testing.T) {
	repo := &refundRepositoryStub{
		due: []*domain.Refund{{
			RefundNo:              "refund-1",
			PaymentNo:             testPaymentNo,
			ProviderTransactionID: stringPointer(testProviderNo),
			AmountCents:           3998,
			Reason:                domain.RefundReasonOrderCancelled,
			Status:                domain.RefundStatusPending,
			Attempts:              6,
		}},
	}
	processor := application.NewRefundProcessor(repo, &refundGatewayStub{
		err: domain.ErrPaymentProviderUnavailable,
	})

	_ = processor.ProcessDue(context.Background(), 10)
	if repo.failedNo != "" {
		t.Fatalf("refund must stay self-healing, got failed %q", repo.failedNo)
	}
	if time.Until(repo.rescheduledAt) < 25*time.Minute {
		t.Fatalf("slow backoff = %s, want ~30m", time.Until(repo.rescheduledAt))
	}
}

func TestRefundProcessorStopsAutomaticRetryWithoutFailingTheRefund(t *testing.T) {
	repository := &refundRepositoryStub{due: []*domain.Refund{{
		RefundNo:              "refund-1",
		PaymentNo:             testPaymentNo,
		ProviderTransactionID: stringPointer(testProviderNo),
		Status:                domain.RefundStatusPending,
		Attempts:              10,
	}}}
	processor := application.NewRefundProcessor(repository, &refundGatewayStub{err: domain.ErrPaymentProviderUnavailable})
	if err := processor.ProcessDue(context.Background(), 10); !errors.Is(err, domain.ErrPaymentProviderUnavailable) {
		t.Fatalf("process refunds: %v", err)
	}
	if !repository.retryStopped || repository.rescheduledNo != "refund-1" || repository.failedNo != "" {
		t.Fatalf("refund should stop for review: %+v", repository)
	}
}

func TestRefundProcessorMarksPermanentFailureOnlyOnConflictOrMissingTx(t *testing.T) {
	t.Run("conflict", func(t *testing.T) {
		repo := &refundRepositoryStub{
			due: []*domain.Refund{{
				RefundNo:              "refund-1",
				PaymentNo:             testPaymentNo,
				ProviderTransactionID: stringPointer(testProviderNo),
				AmountCents:           3998,
				Reason:                domain.RefundReasonOrderCancelled,
				Status:                domain.RefundStatusPending,
				Attempts:              1,
			}},
		}
		processor := application.NewRefundProcessor(repo, &refundGatewayStub{
			err: fmt.Errorf("%w: amount mismatch", domain.ErrPaymentConflict),
		})

		err := processor.ProcessDue(context.Background(), 10)
		if !errors.Is(err, domain.ErrPaymentConflict) {
			t.Fatalf("error = %v, want %v", err, domain.ErrPaymentConflict)
		}
		if repo.failedNo != "refund-1" || repo.failedCause == "" || repo.rescheduledNo != "" {
			t.Fatalf("failed/rescheduled = %q(%q)/%q", repo.failedNo, repo.failedCause, repo.rescheduledNo)
		}
	})

	t.Run("missing provider transaction", func(t *testing.T) {
		repo := &refundRepositoryStub{
			due: []*domain.Refund{{
				RefundNo:    "refund-2",
				PaymentNo:   testPaymentNo,
				AmountCents: 3998,
				Status:      domain.RefundStatusPending,
				Attempts:    1,
			}},
		}
		processor := application.NewRefundProcessor(repo, &refundGatewayStub{})

		if err := processor.ProcessDue(context.Background(), 10); err == nil {
			t.Fatal("expected error for missing provider transaction")
		}
		if repo.failedNo != "refund-2" || repo.failedCause == "" {
			t.Fatalf("failed = %q/%q", repo.failedNo, repo.failedCause)
		}
	})
}
