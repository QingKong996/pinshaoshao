package service_test

import (
	"context"
	"errors"
	"testing"
	"time"

	orderapperr "pinshaoshao/internal/feature/order/apperr"
	"pinshaoshao/internal/feature/order/paymentport"
	"pinshaoshao/internal/feature/payment/apperr"
	"pinshaoshao/internal/feature/payment/model"
	"pinshaoshao/internal/feature/payment/service"

	"github.com/google/uuid"
)

const (
	testPaymentNo     = "4f2614df-f674-4b5e-a9e4-3fc5e7f62013"
	testProviderNo    = "8ad23f19-24f5-48b8-bbc7-243e1f1e0a98"
	testEventID       = "a1c6cfe8-e77b-4ac2-b8bf-c6a0f56673f1"
	testWebhookTarget = "http://localhost:8080/api/v1/payment/webhook"
)

type repositoryStub struct {
	createForOrder               func(context.Context, int, int, string) (*model.Payment, bool, error)
	getForUser                   func(context.Context, int, string) (*model.Payment, error)
	getForOrder                  func(context.Context, int, int) (*model.Payment, error)
	getForPayment                func(context.Context, int, string) (*model.Payment, error)
	markProviderCreateAttempted  func(context.Context, int, string) error
	setProviderTransaction       func(context.Context, string, string) error
	enqueueProviderClose         func(context.Context, string, string) error
	applyPaidCallback            func(context.Context, model.PaidCallback) (*model.Payment, error)
	prepareLatePayment           func(context.Context, string, string) error
	getProviderCloseTargetForUsr func(context.Context, int, int) (*model.ProviderCloseTarget, error)
	getProviderCloseTarget       func(context.Context, int) (*model.ProviderCloseTarget, error)
	claimForOrder                func(context.Context, int, int, time.Duration) (*model.ReconciliationTarget, error)
	claimDue                     func(context.Context, time.Duration) (*model.ReconciliationTarget, error)
	reschedule                   func(context.Context, string, time.Time, string) error
	stop                         func(context.Context, string, string) error
}

func (s *repositoryStub) CreateForOrder(
	ctx context.Context,
	userID int,
	orderID int,
	paymentNo string,
) (*model.Payment, bool, error) {
	return s.createForOrder(ctx, userID, orderID, paymentNo)
}

func (s *repositoryStub) GetForUser(
	ctx context.Context,
	userID int,
	paymentNo string,
) (*model.Payment, error) {
	return s.getForUser(ctx, userID, paymentNo)
}

func (s *repositoryStub) GetForOrder(
	ctx context.Context,
	userID int,
	orderID int,
) (*model.Payment, error) {
	return s.getForOrder(ctx, userID, orderID)
}

func (s *repositoryStub) GetForPayment(
	ctx context.Context,
	userID int,
	paymentNo string,
) (*model.Payment, error) {
	return s.getForPayment(ctx, userID, paymentNo)
}

func (s *repositoryStub) MarkProviderCreateAttempted(
	ctx context.Context,
	userID int,
	paymentNo string,
) error {
	if s.markProviderCreateAttempted == nil {
		return nil
	}
	return s.markProviderCreateAttempted(ctx, userID, paymentNo)
}

func (s *repositoryStub) SetProviderTransaction(
	ctx context.Context,
	paymentNo string,
	providerTransactionID string,
) error {
	if s.setProviderTransaction == nil {
		return nil
	}
	return s.setProviderTransaction(ctx, paymentNo, providerTransactionID)
}

func (s *repositoryStub) EnqueueProviderClose(
	ctx context.Context,
	paymentNo string,
	providerTransactionID string,
) error {
	if s.enqueueProviderClose == nil {
		return nil
	}
	return s.enqueueProviderClose(ctx, paymentNo, providerTransactionID)
}

func (s *repositoryStub) ApplyPaidCallback(
	ctx context.Context,
	callback model.PaidCallback,
) (*model.Payment, error) {
	return s.applyPaidCallback(ctx, callback)
}

func (s *repositoryStub) PrepareLatePayment(
	ctx context.Context,
	paymentNo string,
	providerTransactionID string,
) error {
	if s.prepareLatePayment == nil {
		return nil
	}
	return s.prepareLatePayment(ctx, paymentNo, providerTransactionID)
}

func (s *repositoryStub) GetProviderCloseTargetForUser(
	ctx context.Context,
	userID int,
	orderID int,
) (*model.ProviderCloseTarget, error) {
	if s.getProviderCloseTargetForUsr == nil {
		return nil, nil
	}
	return s.getProviderCloseTargetForUsr(ctx, userID, orderID)
}

func (s *repositoryStub) GetProviderCloseTarget(
	ctx context.Context,
	orderID int,
) (*model.ProviderCloseTarget, error) {
	if s.getProviderCloseTarget == nil {
		return nil, nil
	}
	return s.getProviderCloseTarget(ctx, orderID)
}

func (s *repositoryStub) ClaimReconciliationForOrder(
	ctx context.Context,
	userID int,
	orderID int,
	lease time.Duration,
) (*model.ReconciliationTarget, error) {
	return s.claimForOrder(ctx, userID, orderID, lease)
}

func (s *repositoryStub) ClaimDueReconciliation(
	ctx context.Context,
	lease time.Duration,
) (*model.ReconciliationTarget, error) {
	return s.claimDue(ctx, lease)
}

func (s *repositoryStub) RescheduleReconciliation(
	ctx context.Context,
	paymentNo string,
	nextAt time.Time,
	lastError string,
) error {
	return s.reschedule(ctx, paymentNo, nextAt, lastError)
}

func (s *repositoryStub) StopReconciliation(
	ctx context.Context,
	paymentNo string,
	lastError string,
) error {
	if s.stop == nil {
		return nil
	}
	return s.stop(ctx, paymentNo, lastError)
}

type gatewayStub struct {
	create          func(context.Context, model.ProviderPaymentRequest) (*model.ProviderPaymentResult, error)
	get             func(context.Context, string) (*model.ProviderPaymentResult, error)
	getByMerchantNo func(context.Context, string) (*model.ProviderPaymentResult, error)
	closePayment    func(context.Context, string) error
}

func (s gatewayStub) CreatePayment(
	ctx context.Context,
	input model.ProviderPaymentRequest,
) (*model.ProviderPaymentResult, error) {
	return s.create(ctx, input)
}

func (s gatewayStub) GetPayment(
	ctx context.Context,
	providerPaymentNo string,
) (*model.ProviderPaymentResult, error) {
	return s.get(ctx, providerPaymentNo)
}

func (s gatewayStub) GetPaymentByMerchantNo(
	ctx context.Context,
	merchantOrderNo string,
) (*model.ProviderPaymentResult, error) {
	return s.getByMerchantNo(ctx, merchantOrderNo)
}

func (s gatewayStub) ClosePayment(ctx context.Context, providerPaymentNo string) error {
	return s.closePayment(ctx, providerPaymentNo)
}

type orderCancellerStub struct {
	cancel       func(context.Context, int, int) error
	cancelClosed func(context.Context, int, int) (bool, error)
}

func (s orderCancellerStub) CancelForPayment(ctx context.Context, userID int, orderID int) error {
	return s.cancel(ctx, userID, orderID)
}

func (s orderCancellerStub) CancelForClosedPayment(ctx context.Context, userID int, orderID int) (bool, error) {
	if s.cancelClosed == nil {
		return false, nil
	}
	return s.cancelClosed(ctx, userID, orderID)
}

type orderExpirerStub struct {
	expire func(context.Context, int) error
}

func (s orderExpirerStub) ExpireForLatePayment(ctx context.Context, orderID int) error {
	return s.expire(ctx, orderID)
}

func TestPaymentServiceCreateUsesSinglePaymentPerOrder(t *testing.T) {
	repository := &repositoryStub{}
	payment := &model.Payment{PaymentNo: testPaymentNo, OrderID: 7}
	repository.createForOrder = func(
		_ context.Context,
		userID int,
		orderID int,
		paymentNo string,
	) (*model.Payment, bool, error) {
		if userID != 3 || orderID != 7 {
			t.Fatalf("arguments = %d/%d, want 3/7", userID, orderID)
		}
		if _, err := uuid.Parse(paymentNo); err != nil {
			t.Fatalf("payment number = %q: %v", paymentNo, err)
		}
		return payment, true, nil
	}
	paymentService := service.NewPaymentService(repository, service.Config{})

	got, created, err := paymentService.Create(context.Background(), 3, 7)
	if err != nil {
		t.Fatalf("create payment: %v", err)
	}
	if !created || got != payment {
		t.Fatalf("result = %p/%t, want %p/true", got, created, payment)
	}
}

func TestPaymentServicePayCreatesIdempotentProviderSession(t *testing.T) {
	now := time.Now()
	expiresAt := now.Add(20 * time.Minute)
	payment := &model.Payment{
		PaymentNo:      testPaymentNo,
		OrderID:        7,
		Status:         model.PaymentStatusPending,
		AmountCents:    3998,
		OrderExpiresAt: expiresAt,
		CreatedAt:      now.Add(-10 * time.Minute),
	}
	updated := &model.Payment{
		PaymentNo:             testPaymentNo,
		OrderID:               7,
		Status:                model.PaymentStatusPending,
		AmountCents:           3998,
		ProviderTransactionID: stringPointer(testProviderNo),
	}
	getCalls := 0
	repository := &repositoryStub{
		getForPayment: func(_ context.Context, userID int, paymentNo string) (*model.Payment, error) {
			if userID != 3 || paymentNo != testPaymentNo {
				t.Fatalf("get payment arguments = %d/%q", userID, paymentNo)
			}
			getCalls++
			if getCalls == 1 {
				return payment, nil
			}
			return updated, nil
		},
		setProviderTransaction: func(_ context.Context, paymentNo string, providerNo string) error {
			if paymentNo != testPaymentNo || providerNo != testProviderNo {
				t.Fatalf("provider transaction = %q/%q", paymentNo, providerNo)
			}
			return nil
		},
	}
	var gatewayInput model.ProviderPaymentRequest
	gateway := gatewayStub{create: func(
		_ context.Context,
		input model.ProviderPaymentRequest,
	) (*model.ProviderPaymentResult, error) {
		gatewayInput = input
		return &model.ProviderPaymentResult{
			PaymentNo:   testProviderNo,
			MerchantNo:  testPaymentNo,
			Status:      "pending",
			AmountCents: 3998,
			Currency:    model.CurrencyCNY,
			CheckoutURL: "http://localhost:8080/mockpay/checkout/" + testProviderNo,
		}, nil
	}}
	paymentService := service.NewPaymentService(repository, service.Config{
		Gateway:       gateway,
		NotifyURL:     testWebhookTarget,
		ReturnURLBase: "http://localhost:5173",
	})

	session, err := paymentService.Pay(context.Background(), 3, testPaymentNo)
	if err != nil {
		t.Fatalf("pay payment: %v", err)
	}
	if gatewayInput.MerchantOrderNo != testPaymentNo ||
		gatewayInput.AmountCents != 3998 ||
		gatewayInput.NotifyURL != testWebhookTarget ||
		gatewayInput.ReturnURL != "http://localhost:5173/orders/7" {
		t.Fatalf("gateway input = %+v", gatewayInput)
	}
	if gatewayInput.ExpiresIn <= 19*time.Minute || gatewayInput.ExpiresIn > 20*time.Minute {
		t.Fatalf("gateway expiry = %s, want remaining order window", gatewayInput.ExpiresIn)
	}
	if session.Payment.Status != model.PaymentStatusPending || session.CheckoutURL == "" {
		t.Fatalf("session = %+v", session)
	}
}

func TestPaymentServicePayRejectsMismatchedProviderResponse(t *testing.T) {
	payment := &model.Payment{
		PaymentNo:      testPaymentNo,
		OrderID:        7,
		Status:         model.PaymentStatusPending,
		AmountCents:    3998,
		OrderExpiresAt: time.Now().Add(20 * time.Minute),
	}
	repository := &repositoryStub{
		getForPayment: func(context.Context, int, string) (*model.Payment, error) {
			return payment, nil
		},
		setProviderTransaction: func(context.Context, string, string) error {
			t.Fatal("provider transaction must not be stored for an invalid response")
			return nil
		},
	}
	gateway := gatewayStub{create: func(
		context.Context,
		model.ProviderPaymentRequest,
	) (*model.ProviderPaymentResult, error) {
		return &model.ProviderPaymentResult{
			PaymentNo:   testProviderNo,
			MerchantNo:  testPaymentNo,
			Status:      "pending",
			AmountCents: 1,
			Currency:    model.CurrencyCNY,
			CheckoutURL: "http://localhost:8080/mockpay/checkout/" + testProviderNo,
		}, nil
	}}
	paymentService := service.NewPaymentService(repository, service.Config{Gateway: gateway})

	_, err := paymentService.Pay(context.Background(), 3, testPaymentNo)
	if !errors.Is(err, apperr.ErrPaymentProviderInvalid) {
		t.Fatalf("error = %v, want %v", err, apperr.ErrPaymentProviderInvalid)
	}
}

func TestPaymentServicePayClosesProviderSessionWhenLocalPaymentWasCancelled(t *testing.T) {
	payment := &model.Payment{
		PaymentNo:      testPaymentNo,
		OrderID:        7,
		Status:         model.PaymentStatusPending,
		AmountCents:    3998,
		OrderExpiresAt: time.Now().Add(20 * time.Minute),
	}
	repository := &repositoryStub{
		getForPayment: func(context.Context, int, string) (*model.Payment, error) {
			return payment, nil
		},
		setProviderTransaction: func(context.Context, string, string) error {
			return apperr.ErrPaymentClosed
		},
	}
	var closedProviderNo string
	gateway := gatewayStub{
		create: func(
			context.Context,
			model.ProviderPaymentRequest,
		) (*model.ProviderPaymentResult, error) {
			return &model.ProviderPaymentResult{
				PaymentNo:   testProviderNo,
				MerchantNo:  testPaymentNo,
				Status:      "pending",
				AmountCents: 3998,
				Currency:    model.CurrencyCNY,
				CheckoutURL: "http://localhost:8080/mockpay/checkout/" + testProviderNo,
			}, nil
		},
		closePayment: func(_ context.Context, providerNo string) error {
			closedProviderNo = providerNo
			return nil
		},
	}
	paymentService := service.NewPaymentService(repository, service.Config{Gateway: gateway})

	_, err := paymentService.Pay(context.Background(), 3, testPaymentNo)
	if !errors.Is(err, apperr.ErrPaymentClosed) {
		t.Fatalf("error = %v, want %v", err, apperr.ErrPaymentClosed)
	}
	if closedProviderNo != testProviderNo {
		t.Fatalf("closed provider payment = %q, want %q", closedProviderNo, testProviderNo)
	}
}

func TestPaymentServicePayRejectsOrderWithinProviderMinimumTTL(t *testing.T) {
	payment := &model.Payment{
		PaymentNo:      testPaymentNo,
		OrderID:        7,
		Status:         model.PaymentStatusPending,
		AmountCents:    3998,
		OrderExpiresAt: time.Now().Add(30 * time.Second),
	}
	repository := &repositoryStub{
		getForPayment: func(context.Context, int, string) (*model.Payment, error) {
			return payment, nil
		},
	}
	gateway := gatewayStub{create: func(
		context.Context,
		model.ProviderPaymentRequest,
	) (*model.ProviderPaymentResult, error) {
		t.Fatal("provider must not be called for an order too close to expiry")
		return nil, nil
	}}
	paymentService := service.NewPaymentService(repository, service.Config{Gateway: gateway})

	_, err := paymentService.Pay(context.Background(), 3, testPaymentNo)
	if !errors.Is(err, apperr.ErrOrderNotPayable) {
		t.Fatalf("error = %v, want %v", err, apperr.ErrOrderNotPayable)
	}
}

func TestPaymentServicePaySettlesPaidProviderImmediately(t *testing.T) {
	paidAt := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	payment := &model.Payment{
		PaymentNo:      testPaymentNo,
		OrderID:        7,
		Status:         model.PaymentStatusPending,
		AmountCents:    3998,
		OrderExpiresAt: time.Now().Add(20 * time.Minute),
	}
	paid := &model.Payment{
		PaymentNo:             testPaymentNo,
		OrderID:               7,
		Status:                model.PaymentStatusSucceeded,
		AmountCents:           3998,
		ProviderTransactionID: stringPointer(testProviderNo),
		PaidAt:                &paidAt,
	}
	applyCalls := 0
	stopCalls := 0
	repository := &repositoryStub{
		getForPayment: func(context.Context, int, string) (*model.Payment, error) {
			return payment, nil
		},
		applyPaidCallback: func(_ context.Context, callback model.PaidCallback) (*model.Payment, error) {
			applyCalls++
			if callback.PaymentNo != testPaymentNo ||
				callback.ProviderTransactionID != testProviderNo ||
				!callback.PaidAt.Equal(paidAt) {
				t.Fatalf("callback = %+v", callback)
			}
			return paid, nil
		},
		stop: func(_ context.Context, paymentNo string, lastError string) error {
			stopCalls++
			if paymentNo != testPaymentNo || lastError != "" {
				t.Fatalf("stop = %q/%q", paymentNo, lastError)
			}
			return nil
		},
	}
	gateway := gatewayStub{create: func(
		context.Context,
		model.ProviderPaymentRequest,
	) (*model.ProviderPaymentResult, error) {
		return &model.ProviderPaymentResult{
			PaymentNo:   testProviderNo,
			MerchantNo:  testPaymentNo,
			Status:      "paid",
			AmountCents: 3998,
			Currency:    model.CurrencyCNY,
			PaidAt:      paidAt,
		}, nil
	}}
	paymentService := service.NewPaymentService(repository, service.Config{Gateway: gateway})

	session, err := paymentService.Pay(context.Background(), 3, testPaymentNo)
	if err != nil {
		t.Fatalf("pay payment: %v", err)
	}
	if session.Payment != paid || session.CheckoutURL != "" || applyCalls != 1 || stopCalls != 1 {
		t.Fatalf("session/apply/stop = %+v/%d/%d, want paid/1/1", session, applyCalls, stopCalls)
	}
}

func TestPaymentServicePayEnqueuesCloseWhenOrphanCloseFails(t *testing.T) {
	payment := &model.Payment{
		PaymentNo:      testPaymentNo,
		OrderID:        7,
		Status:         model.PaymentStatusPending,
		AmountCents:    3998,
		OrderExpiresAt: time.Now().Add(20 * time.Minute),
	}
	var enqueuedPaymentNo, enqueuedProviderNo string
	repository := &repositoryStub{
		getForPayment: func(context.Context, int, string) (*model.Payment, error) {
			return payment, nil
		},
		setProviderTransaction: func(context.Context, string, string) error {
			return apperr.ErrPaymentClosed
		},
		enqueueProviderClose: func(_ context.Context, paymentNo string, providerNo string) error {
			enqueuedPaymentNo = paymentNo
			enqueuedProviderNo = providerNo
			return nil
		},
	}
	gateway := gatewayStub{
		create: func(context.Context, model.ProviderPaymentRequest) (*model.ProviderPaymentResult, error) {
			return &model.ProviderPaymentResult{
				PaymentNo:   testProviderNo,
				MerchantNo:  testPaymentNo,
				Status:      "pending",
				AmountCents: 3998,
				Currency:    model.CurrencyCNY,
				CheckoutURL: "http://localhost:8080/mockpay/checkout/" + testProviderNo,
			}, nil
		},
		closePayment: func(context.Context, string) error {
			return apperr.ErrPaymentProviderUnavailable
		},
	}
	paymentService := service.NewPaymentService(repository, service.Config{Gateway: gateway})

	_, err := paymentService.Pay(context.Background(), 3, testPaymentNo)
	if !errors.Is(err, apperr.ErrPaymentClosed) {
		t.Fatalf("error = %v, want %v", err, apperr.ErrPaymentClosed)
	}
	if enqueuedPaymentNo != testPaymentNo || enqueuedProviderNo != testProviderNo {
		t.Fatalf("enqueued = %q/%q, want %q/%q", enqueuedPaymentNo, enqueuedProviderNo, testPaymentNo, testProviderNo)
	}
}

func TestPaymentServiceCloseCancelsOrderAndReloadsPayment(t *testing.T) {
	payment := &model.Payment{
		PaymentNo: testPaymentNo,
		OrderID:   7,
		Status:    model.PaymentStatusPending,
	}
	closed := &model.Payment{
		PaymentNo: testPaymentNo,
		OrderID:   7,
		Status:    model.PaymentStatusClosed,
	}
	getCalls := 0
	repository := &repositoryStub{
		getForUser: func(_ context.Context, userID int, paymentNo string) (*model.Payment, error) {
			if userID != 3 || paymentNo != testPaymentNo {
				t.Fatalf("get payment arguments = %d/%q", userID, paymentNo)
			}
			getCalls++
			if getCalls == 1 {
				return payment, nil
			}
			return closed, nil
		},
	}
	var cancelledUserID, cancelledOrderID int
	paymentService := service.NewPaymentService(repository, service.Config{
		OrderCanceller: orderCancellerStub{cancel: func(
			_ context.Context,
			userID int,
			orderID int,
		) error {
			cancelledUserID = userID
			cancelledOrderID = orderID
			return nil
		}},
	})

	got, err := paymentService.Close(context.Background(), 3, testPaymentNo)
	if err != nil {
		t.Fatalf("close payment: %v", err)
	}
	if got != closed || cancelledUserID != 3 || cancelledOrderID != 7 {
		t.Fatalf(
			"result/order = %+v/%d/%d, want %+v/3/7",
			got,
			cancelledUserID,
			cancelledOrderID,
			closed,
		)
	}
}

func TestPaymentServiceCloseRequiresOrderCanceller(t *testing.T) {
	repository := &repositoryStub{
		getForUser: func(context.Context, int, string) (*model.Payment, error) {
			return &model.Payment{
				PaymentNo: testPaymentNo,
				OrderID:   7,
				Status:    model.PaymentStatusPending,
			}, nil
		},
	}
	paymentService := service.NewPaymentService(repository, service.Config{})

	_, err := paymentService.Close(context.Background(), 3, testPaymentNo)
	if !errors.Is(err, apperr.ErrInternalServer) {
		t.Fatalf("error = %v, want %v", err, apperr.ErrInternalServer)
	}
}

func TestPaymentServiceCloseCancelsPendingOrderWhenPaymentAlreadyClosed(t *testing.T) {
	closed := &model.Payment{PaymentNo: testPaymentNo, OrderID: 7, Status: model.PaymentStatusClosed}
	repository := &repositoryStub{
		getForUser: func(context.Context, int, string) (*model.Payment, error) {
			return closed, nil
		},
	}
	cancelCalls := 0
	paymentService := service.NewPaymentService(repository, service.Config{
		OrderCanceller: orderCancellerStub{cancel: func(_ context.Context, userID int, orderID int) error {
			cancelCalls++
			if userID != 3 || orderID != 7 {
				t.Fatalf("cancel args = %d/%d, want 3/7", userID, orderID)
			}
			return nil
		}},
	})

	got, err := paymentService.Close(context.Background(), 3, testPaymentNo)
	if err != nil {
		t.Fatalf("close payment: %v", err)
	}
	if got != closed || cancelCalls != 1 {
		t.Fatalf("result/cancelCalls = %+v/%d, want %+v/1", got, cancelCalls, closed)
	}
}

func TestPaymentServiceCloseRejectsPaidPayment(t *testing.T) {
	repository := &repositoryStub{
		getForUser: func(context.Context, int, string) (*model.Payment, error) {
			return &model.Payment{
				PaymentNo: testPaymentNo,
				Status:    model.PaymentStatusSucceeded,
			}, nil
		},
	}
	paymentService := service.NewPaymentService(repository, service.Config{
		OrderCanceller: orderCancellerStub{cancel: func(context.Context, int, int) error {
			t.Fatal("paid payment must not cancel its order")
			return nil
		}},
	})

	_, err := paymentService.Close(context.Background(), 3, testPaymentNo)
	if !errors.Is(err, apperr.ErrPaymentConflict) {
		t.Fatalf("error = %v, want %v", err, apperr.ErrPaymentConflict)
	}
}

func TestPaymentServiceCloseReturnsOrderCancellationError(t *testing.T) {
	providerNo := testProviderNo
	repository := &repositoryStub{
		getForUser: func(context.Context, int, string) (*model.Payment, error) {
			return &model.Payment{
				PaymentNo:             testPaymentNo,
				Status:                model.PaymentStatusPending,
				ProviderTransactionID: &providerNo,
			}, nil
		},
	}
	paymentService := service.NewPaymentService(repository, service.Config{
		OrderCanceller: orderCancellerStub{cancel: func(context.Context, int, int) error {
			return apperr.ErrPaymentConflict
		}},
	})

	_, err := paymentService.Close(context.Background(), 3, testPaymentNo)
	if !errors.Is(err, apperr.ErrPaymentConflict) {
		t.Fatalf("error = %v, want %v", err, apperr.ErrPaymentConflict)
	}
}

func TestPaymentServiceCloseMapsConcurrentSettlementToConflict(t *testing.T) {
	repository := &repositoryStub{
		getForUser: func(context.Context, int, string) (*model.Payment, error) {
			return &model.Payment{
				PaymentNo: testPaymentNo,
				OrderID:   7,
				Status:    model.PaymentStatusPending,
			}, nil
		},
	}
	paymentService := service.NewPaymentService(repository, service.Config{
		OrderCanceller: orderCancellerStub{cancel: func(context.Context, int, int) error {
			return orderapperr.ErrOrderCannotCancel
		}},
	})

	_, err := paymentService.Close(context.Background(), 3, testPaymentNo)
	if !errors.Is(err, apperr.ErrPaymentConflict) {
		t.Fatalf("error = %v, want %v", err, apperr.ErrPaymentConflict)
	}
}

func TestPaymentServiceHandlePaidCallbackNormalizesProviderEvent(t *testing.T) {
	paidAt := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
	paid := &model.Payment{PaymentNo: testPaymentNo, Status: model.PaymentStatusSucceeded}
	var received model.PaidCallback
	repository := &repositoryStub{
		applyPaidCallback: func(_ context.Context, callback model.PaidCallback) (*model.Payment, error) {
			received = callback
			return paid, nil
		},
	}
	paymentService := service.NewPaymentService(repository, service.Config{})

	got, err := paymentService.HandlePaidCallback(context.Background(), model.PaidCallback{
		EventID:               testEventID,
		EventType:             "payment.paid",
		ProviderTransactionID: testProviderNo,
		PaymentNo:             testPaymentNo,
		AmountCents:           3998,
		Currency:              "cny",
		PaidAt:                paidAt,
	})
	if err != nil {
		t.Fatalf("handle callback: %v", err)
	}
	if got != paid ||
		received.PaymentNo != testPaymentNo ||
		received.ProviderTransactionID != testProviderNo ||
		!received.PaidAt.Equal(paidAt) {
		t.Fatalf("payment/callback = %+v/%+v", got, received)
	}
}

func TestPaymentServiceHandlePaidCallbackRejectsInvalidEvent(t *testing.T) {
	repository := &repositoryStub{
		applyPaidCallback: func(context.Context, model.PaidCallback) (*model.Payment, error) {
			t.Fatal("invalid callback must not reach the repository")
			return nil, nil
		},
	}
	paymentService := service.NewPaymentService(repository, service.Config{})

	_, err := paymentService.HandlePaidCallback(context.Background(), model.PaidCallback{
		EventID:               testEventID,
		EventType:             "payment.closed",
		ProviderTransactionID: testProviderNo,
		PaymentNo:             testPaymentNo,
		AmountCents:           3998,
		Currency:              model.CurrencyCNY,
		PaidAt:                time.Now(),
	})
	if !errors.Is(err, apperr.ErrInvalidCallback) {
		t.Fatalf("error = %v, want %v", err, apperr.ErrInvalidCallback)
	}
}

func TestPaymentServiceHandlePaidCallbackAppliesRepositoryOnce(t *testing.T) {
	paid := &model.Payment{PaymentNo: testPaymentNo, Status: model.PaymentStatusSucceeded}
	applyCalls := 0
	repository := &repositoryStub{
		applyPaidCallback: func(context.Context, model.PaidCallback) (*model.Payment, error) {
			applyCalls++
			return paid, nil
		},
	}
	paymentService := service.NewPaymentService(repository, service.Config{})

	got, err := paymentService.HandlePaidCallback(context.Background(), validPaidCallback())
	if err != nil {
		t.Fatalf("handle late callback: %v", err)
	}
	if got != paid || applyCalls != 1 {
		t.Fatalf("payment/calls = %+v/%d, want %+v/1", got, applyCalls, paid)
	}
}

func TestPaymentServiceHandlePaidCallbackExpiresOrderAndRetries(t *testing.T) {
	paid := &model.Payment{PaymentNo: testPaymentNo, Status: model.PaymentStatusSucceeded}
	applyCalls := 0
	prepareCalls := 0
	repository := &repositoryStub{
		applyPaidCallback: func(context.Context, model.PaidCallback) (*model.Payment, error) {
			applyCalls++
			if applyCalls == 1 {
				return nil, &paymentport.OrderExpiredError{OrderID: 7}
			}
			return paid, nil
		},
		prepareLatePayment: func(_ context.Context, paymentNo string, providerTransactionID string) error {
			prepareCalls++
			if paymentNo != testPaymentNo || providerTransactionID != testProviderNo {
				t.Fatalf("prepare late payment = %q/%q", paymentNo, providerTransactionID)
			}
			return nil
		},
	}
	expiredOrderID := 0
	paymentService := service.NewPaymentService(repository, service.Config{
		OrderExpirer: orderExpirerStub{expire: func(_ context.Context, orderID int) error {
			expiredOrderID = orderID
			return nil
		}},
	})

	got, err := paymentService.HandlePaidCallback(context.Background(), validPaidCallback())
	if err != nil {
		t.Fatalf("handle expired callback: %v", err)
	}
	if got != paid || applyCalls != 2 || prepareCalls != 1 || expiredOrderID != 7 {
		t.Fatalf(
			"payment/calls/prepare/order = %+v/%d/%d/%d, want %+v/2/1/7",
			got,
			applyCalls,
			prepareCalls,
			expiredOrderID,
			paid,
		)
	}
}

func TestPaymentServiceHandlePaidCallbackKeepsReconciliationWhenRetryFails(t *testing.T) {
	applyCalls := 0
	prepareCalls := 0
	expiredOrderID := 0
	retryErr := errors.New("temporary settlement failure")
	repository := &repositoryStub{
		applyPaidCallback: func(context.Context, model.PaidCallback) (*model.Payment, error) {
			applyCalls++
			if applyCalls == 1 {
				return nil, &paymentport.OrderExpiredError{OrderID: 7}
			}
			return nil, retryErr
		},
		prepareLatePayment: func(context.Context, string, string) error {
			prepareCalls++
			return nil
		},
	}
	paymentService := service.NewPaymentService(repository, service.Config{
		OrderExpirer: orderExpirerStub{expire: func(_ context.Context, orderID int) error {
			expiredOrderID = orderID
			return nil
		}},
	})

	_, err := paymentService.HandlePaidCallback(context.Background(), validPaidCallback())
	if !errors.Is(err, retryErr) {
		t.Fatalf("error = %v, want %v", err, retryErr)
	}
	if applyCalls != 2 || prepareCalls != 1 || expiredOrderID != 7 {
		t.Fatalf(
			"apply/prepare/order = %d/%d/%d, want 2/1/7",
			applyCalls,
			prepareCalls,
			expiredOrderID,
		)
	}
}

func TestPaymentServiceHandlePaidCallbackReturnsRepositoryError(t *testing.T) {
	repository := &repositoryStub{
		applyPaidCallback: func(context.Context, model.PaidCallback) (*model.Payment, error) {
			return nil, apperr.ErrPaymentConflict
		},
	}
	paymentService := service.NewPaymentService(repository, service.Config{})

	_, err := paymentService.HandlePaidCallback(context.Background(), validPaidCallback())
	if !errors.Is(err, apperr.ErrPaymentConflict) {
		t.Fatalf("error = %v, want %v", err, apperr.ErrPaymentConflict)
	}
}

func TestPaymentServiceReconcileOrderSettlesPaidPayment(t *testing.T) {
	target := reconciliationTarget()
	paidAt := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	var callback model.PaidCallback
	stopCalls := 0
	repository := &repositoryStub{
		claimForOrder: func(
			_ context.Context,
			userID int,
			orderID int,
			lease time.Duration,
		) (*model.ReconciliationTarget, error) {
			if userID != 3 || orderID != 7 || lease <= 0 {
				t.Fatalf("claim arguments = %d/%d/%s", userID, orderID, lease)
			}
			return target, nil
		},
		applyPaidCallback: func(
			_ context.Context,
			got model.PaidCallback,
		) (*model.Payment, error) {
			callback = got
			return &model.Payment{PaymentNo: testPaymentNo, Status: model.PaymentStatusSucceeded}, nil
		},
		stop: func(_ context.Context, paymentNo string, lastError string) error {
			stopCalls++
			if paymentNo != testPaymentNo || lastError != "" {
				t.Fatalf("stop arguments = %q/%q", paymentNo, lastError)
			}
			return nil
		},
	}
	gateway := gatewayStub{get: func(
		_ context.Context,
		providerPaymentNo string,
	) (*model.ProviderPaymentResult, error) {
		if providerPaymentNo != testProviderNo {
			t.Fatalf("provider payment = %q", providerPaymentNo)
		}
		return &model.ProviderPaymentResult{
			PaymentNo:   testProviderNo,
			MerchantNo:  testPaymentNo,
			Status:      "paid",
			AmountCents: 3998,
			Currency:    model.CurrencyCNY,
			PaidAt:      paidAt,
		}, nil
	}}
	paymentService := service.NewPaymentService(repository, service.Config{Gateway: gateway})

	changed, err := paymentService.ReconcileOrder(context.Background(), 3, 7)
	if err != nil {
		t.Fatalf("reconcile order: %v", err)
	}
	if !changed || stopCalls != 1 {
		t.Fatalf("changed/stop calls = %t/%d, want true/1", changed, stopCalls)
	}
	if callback.PaymentNo != testPaymentNo ||
		callback.ProviderTransactionID != testProviderNo ||
		callback.AmountCents != 3998 ||
		callback.Currency != model.CurrencyCNY ||
		!callback.PaidAt.Equal(paidAt) {
		t.Fatalf("callback = %+v", callback)
	}
	if _, err := uuid.Parse(callback.EventID); err != nil {
		t.Fatalf("event ID = %q: %v", callback.EventID, err)
	}
}

func TestPaymentServiceReconcileOrderSchedulesPendingPayment(t *testing.T) {
	rescheduleCalls := 0
	repository := &repositoryStub{
		claimForOrder: func(
			context.Context,
			int,
			int,
			time.Duration,
		) (*model.ReconciliationTarget, error) {
			return reconciliationTarget(), nil
		},
		reschedule: func(
			_ context.Context,
			paymentNo string,
			nextAt time.Time,
			lastError string,
		) error {
			rescheduleCalls++
			if paymentNo != testPaymentNo || lastError != "" || !nextAt.After(time.Now()) {
				t.Fatalf("reschedule arguments = %q/%s/%q", paymentNo, nextAt, lastError)
			}
			return nil
		},
	}
	gateway := gatewayStub{get: func(
		context.Context,
		string,
	) (*model.ProviderPaymentResult, error) {
		return &model.ProviderPaymentResult{
			PaymentNo:   testProviderNo,
			MerchantNo:  testPaymentNo,
			Status:      "pending",
			AmountCents: 3998,
			Currency:    model.CurrencyCNY,
		}, nil
	}}
	paymentService := service.NewPaymentService(repository, service.Config{Gateway: gateway})

	changed, err := paymentService.ReconcileOrder(context.Background(), 3, 7)
	if err != nil {
		t.Fatalf("reconcile order: %v", err)
	}
	if changed || rescheduleCalls != 1 {
		t.Fatalf("changed/reschedule calls = %t/%d, want false/1", changed, rescheduleCalls)
	}
}

func TestPaymentServiceReconcileOrderRetriesTemporaryFailure(t *testing.T) {
	var storedError string
	repository := &repositoryStub{
		claimForOrder: func(
			context.Context,
			int,
			int,
			time.Duration,
		) (*model.ReconciliationTarget, error) {
			return reconciliationTarget(), nil
		},
		reschedule: func(
			_ context.Context,
			_ string,
			_ time.Time,
			lastError string,
		) error {
			storedError = lastError
			return nil
		},
	}
	gateway := gatewayStub{get: func(
		context.Context,
		string,
	) (*model.ProviderPaymentResult, error) {
		return nil, apperr.ErrPaymentProviderUnavailable
	}}
	paymentService := service.NewPaymentService(repository, service.Config{Gateway: gateway})

	_, err := paymentService.ReconcileOrder(context.Background(), 3, 7)
	if !errors.Is(err, apperr.ErrPaymentProviderUnavailable) {
		t.Fatalf("error = %v, want %v", err, apperr.ErrPaymentProviderUnavailable)
	}
	if storedError == "" {
		t.Fatal("temporary failure was not recorded")
	}
}

func TestPaymentServiceReconcileOrderReschedulesProviderInvalidInsteadOfStopping(t *testing.T) {
	stopCalls := 0
	rescheduleCalls := 0
	var nextAt time.Time
	repository := &repositoryStub{
		claimForOrder: func(
			context.Context,
			int,
			int,
			time.Duration,
		) (*model.ReconciliationTarget, error) {
			target := reconciliationTarget()
			target.Attempts = 6
			target.CreatedAt = time.Now().Add(-10 * time.Minute)
			return target, nil
		},
		reschedule: func(_ context.Context, _ string, scheduled time.Time, lastError string) error {
			rescheduleCalls++
			nextAt = scheduled
			if lastError == "" {
				t.Fatal("reconciliation error was not recorded")
			}
			return nil
		},
		stop: func(context.Context, string, string) error {
			stopCalls++
			return nil
		},
	}
	gateway := gatewayStub{get: func(
		context.Context,
		string,
	) (*model.ProviderPaymentResult, error) {
		return &model.ProviderPaymentResult{
			PaymentNo:   testProviderNo,
			MerchantNo:  testPaymentNo,
			Status:      "paid",
			AmountCents: 1,
			Currency:    model.CurrencyCNY,
			PaidAt:      time.Now(),
		}, nil
	}}
	paymentService := service.NewPaymentService(repository, service.Config{Gateway: gateway})

	_, err := paymentService.ReconcileOrder(context.Background(), 3, 7)
	if !errors.Is(err, apperr.ErrPaymentProviderInvalid) {
		t.Fatalf("error = %v, want %v", err, apperr.ErrPaymentProviderInvalid)
	}
	if stopCalls != 0 || rescheduleCalls != 1 {
		t.Fatalf("stop/reschedule = %d/%d, want 0/1", stopCalls, rescheduleCalls)
	}
	if time.Until(nextAt) < 25*time.Minute {
		t.Fatalf("degraded backoff = %s, want ~30m", time.Until(nextAt))
	}
}

func TestPaymentServiceReconcileOrderStopsAfterMaxAge(t *testing.T) {
	stopCalls := 0
	repository := &repositoryStub{
		claimForOrder: func(
			context.Context,
			int,
			int,
			time.Duration,
		) (*model.ReconciliationTarget, error) {
			target := reconciliationTarget()
			target.CreatedAt = time.Now().Add(-8 * 24 * time.Hour)
			return target, nil
		},
		stop: func(_ context.Context, _ string, lastError string) error {
			stopCalls++
			if lastError == "" {
				t.Fatal("stop error was not recorded")
			}
			return nil
		},
	}
	gateway := gatewayStub{get: func(
		context.Context,
		string,
	) (*model.ProviderPaymentResult, error) {
		return nil, apperr.ErrPaymentProviderUnavailable
	}}
	paymentService := service.NewPaymentService(repository, service.Config{Gateway: gateway})

	_, err := paymentService.ReconcileOrder(context.Background(), 3, 7)
	if !errors.Is(err, apperr.ErrPaymentProviderUnavailable) {
		t.Fatalf("error = %v, want %v", err, apperr.ErrPaymentProviderUnavailable)
	}
	if stopCalls != 1 {
		t.Fatalf("stop calls = %d, want 1", stopCalls)
	}
}

func TestPaymentServiceReconcileOrderClosesProviderClosedPaymentAndCancelsOrder(t *testing.T) {
	stopCalls := 0
	cancelClosedCalls := 0
	setProviderCalls := 0
	repository := &repositoryStub{
		claimForOrder: func(
			context.Context,
			int,
			int,
			time.Duration,
		) (*model.ReconciliationTarget, error) {
			return reconciliationTarget(), nil
		},
		setProviderTransaction: func(
			_ context.Context,
			paymentNo string,
			providerPaymentNo string,
		) error {
			setProviderCalls++
			if paymentNo != testPaymentNo || providerPaymentNo != testProviderNo {
				t.Fatalf("provider transaction arguments = %q/%q", paymentNo, providerPaymentNo)
			}
			return nil
		},
		stop: func(_ context.Context, _ string, _ string) error {
			stopCalls++
			return nil
		},
	}
	gateway := gatewayStub{get: func(
		context.Context,
		string,
	) (*model.ProviderPaymentResult, error) {
		return &model.ProviderPaymentResult{
			PaymentNo:   testProviderNo,
			MerchantNo:  testPaymentNo,
			Status:      "closed",
			AmountCents: 3998,
			Currency:    model.CurrencyCNY,
		}, nil
	}}
	paymentService := service.NewPaymentService(repository, service.Config{
		Gateway: gateway,
		OrderCanceller: orderCancellerStub{
			cancelClosed: func(_ context.Context, userID int, orderID int) (bool, error) {
				cancelClosedCalls++
				if userID != 3 || orderID != 7 {
					t.Fatalf("cancelClosed args = %d/%d, want 3/7", userID, orderID)
				}
				return true, nil
			},
		},
	})

	changed, err := paymentService.ReconcileOrder(context.Background(), 3, 7)
	if err != nil {
		t.Fatalf("reconcile order: %v", err)
	}
	if !changed || setProviderCalls != 1 || stopCalls != 1 || cancelClosedCalls != 1 {
		t.Fatalf(
			"changed/setProvider/stop/cancelClosed = %t/%d/%d/%d, want true/1/1/1",
			changed,
			setProviderCalls,
			stopCalls,
			cancelClosedCalls,
		)
	}
}

func TestPaymentServiceReconcileOrderRecoversDoubleWriteByMerchantNo(t *testing.T) {
	paidAt := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	attemptedAt := time.Now().Add(-time.Minute)
	applyCalls := 0
	stopCalls := 0
	repository := &repositoryStub{
		claimForOrder: func(context.Context, int, int, time.Duration) (*model.ReconciliationTarget, error) {
			target := reconciliationTarget()
			target.ProviderTransactionID = ""
			target.ProviderCreateAttemptedAt = &attemptedAt
			return target, nil
		},
		applyPaidCallback: func(_ context.Context, callback model.PaidCallback) (*model.Payment, error) {
			applyCalls++
			if callback.ProviderTransactionID != testProviderNo || callback.PaymentNo != testPaymentNo {
				t.Fatalf("callback = %+v", callback)
			}
			return &model.Payment{PaymentNo: testPaymentNo, Status: model.PaymentStatusSucceeded}, nil
		},
		stop: func(context.Context, string, string) error {
			stopCalls++
			return nil
		},
	}
	gateway := gatewayStub{
		getByMerchantNo: func(_ context.Context, merchantNo string) (*model.ProviderPaymentResult, error) {
			if merchantNo != testPaymentNo {
				t.Fatalf("merchant no = %q, want %q", merchantNo, testPaymentNo)
			}
			return &model.ProviderPaymentResult{
				PaymentNo:   testProviderNo,
				MerchantNo:  testPaymentNo,
				Status:      "paid",
				AmountCents: 3998,
				Currency:    model.CurrencyCNY,
				PaidAt:      paidAt,
			}, nil
		},
	}
	paymentService := service.NewPaymentService(repository, service.Config{Gateway: gateway})

	changed, err := paymentService.ReconcileOrder(context.Background(), 3, 7)
	if err != nil {
		t.Fatalf("reconcile order: %v", err)
	}
	if !changed || applyCalls != 1 || stopCalls != 1 {
		t.Fatalf("changed/apply/stop = %t/%d/%d, want true/1/1", changed, applyCalls, stopCalls)
	}
}

func TestPaymentServiceCloseProviderSettlesOnConflict(t *testing.T) {
	paidAt := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	applyCalls := 0
	repository := &repositoryStub{
		getProviderCloseTargetForUsr: func(context.Context, int, int) (*model.ProviderCloseTarget, error) {
			return &model.ProviderCloseTarget{
				PaymentNo:             testPaymentNo,
				OrderID:               7,
				UserID:                3,
				Status:                model.PaymentStatusPending,
				OrderStatus:           "pending_payment",
				AmountCents:           3998,
				ProviderTransactionID: stringPointer(testProviderNo),
			}, nil
		},
		applyPaidCallback: func(context.Context, model.PaidCallback) (*model.Payment, error) {
			applyCalls++
			return &model.Payment{PaymentNo: testPaymentNo, Status: model.PaymentStatusSucceeded}, nil
		},
	}
	gateway := gatewayStub{
		closePayment: func(context.Context, string) error {
			return apperr.ErrPaymentConflict
		},
		get: func(context.Context, string) (*model.ProviderPaymentResult, error) {
			return &model.ProviderPaymentResult{
				PaymentNo:   testProviderNo,
				MerchantNo:  testPaymentNo,
				Status:      "paid",
				AmountCents: 3998,
				Currency:    model.CurrencyCNY,
				PaidAt:      paidAt,
			}, nil
		},
	}
	paymentService := service.NewPaymentService(repository, service.Config{Gateway: gateway})

	outcome, err := paymentService.CloseProviderForUserOrder(context.Background(), 3, 7)
	if err != nil {
		t.Fatalf("close provider: %v", err)
	}
	if outcome != paymentport.ProviderCloseAlreadyPaid || applyCalls != 1 {
		t.Fatalf("outcome/applyCalls = %v/%d, want AlreadyPaid/1", outcome, applyCalls)
	}
}

func TestPaymentServiceCloseProviderHandlesDoubleWriteNotFoundGrace(t *testing.T) {
	recent := time.Now().Add(-2 * time.Second)
	old := time.Now().Add(-time.Minute)
	attemptedAt := &recent
	repository := &repositoryStub{
		getProviderCloseTarget: func(context.Context, int) (*model.ProviderCloseTarget, error) {
			return &model.ProviderCloseTarget{
				PaymentNo:                 testPaymentNo,
				OrderID:                   7,
				UserID:                    3,
				Status:                    model.PaymentStatusPending,
				OrderStatus:               "pending_payment",
				AmountCents:               3998,
				ProviderCreateAttemptedAt: attemptedAt,
			}, nil
		},
	}
	gateway := gatewayStub{
		getByMerchantNo: func(context.Context, string) (*model.ProviderPaymentResult, error) {
			return nil, apperr.ErrPaymentProviderNotFound
		},
	}
	paymentService := service.NewPaymentService(repository, service.Config{Gateway: gateway})

	if _, err := paymentService.CloseProviderForOrder(context.Background(), 7); !errors.Is(err, apperr.ErrPaymentProviderUnavailable) {
		t.Fatalf("in-flight error = %v, want %v", err, apperr.ErrPaymentProviderUnavailable)
	}

	attemptedAt = &old
	outcome, err := paymentService.CloseProviderForOrder(context.Background(), 7)
	if err != nil {
		t.Fatalf("past-grace close: %v", err)
	}
	if outcome != paymentport.ProviderCloseUnconfirmed {
		t.Fatalf("outcome = %v, want Unconfirmed", outcome)
	}
}

func TestPaymentServiceCloseProviderKeepsReconciliationWhenKnownTransactionIsMissing(t *testing.T) {
	providerNo := testProviderNo
	repository := &repositoryStub{
		getProviderCloseTarget: func(context.Context, int) (*model.ProviderCloseTarget, error) {
			return &model.ProviderCloseTarget{
				PaymentNo:             testPaymentNo,
				OrderID:               7,
				UserID:                3,
				Status:                model.PaymentStatusPending,
				OrderStatus:           "pending_payment",
				AmountCents:           3998,
				ProviderTransactionID: &providerNo,
			}, nil
		},
	}
	gateway := gatewayStub{
		closePayment: func(context.Context, string) error {
			return apperr.ErrPaymentProviderNotFound
		},
	}
	paymentService := service.NewPaymentService(repository, service.Config{Gateway: gateway})

	outcome, err := paymentService.CloseProviderForOrder(context.Background(), 7)
	if err != nil {
		t.Fatalf("close provider: %v", err)
	}
	if outcome != paymentport.ProviderCloseUnconfirmed {
		t.Fatalf("outcome = %v, want Unconfirmed", outcome)
	}
}

func TestPaymentServiceReconcileOrderSkipsPaymentThatIsNotDue(t *testing.T) {
	repository := &repositoryStub{
		claimForOrder: func(
			context.Context,
			int,
			int,
			time.Duration,
		) (*model.ReconciliationTarget, error) {
			return nil, nil
		},
	}
	gateway := gatewayStub{get: func(
		context.Context,
		string,
	) (*model.ProviderPaymentResult, error) {
		t.Fatal("provider must not be called when reconciliation is not due")
		return nil, nil
	}}
	paymentService := service.NewPaymentService(repository, service.Config{Gateway: gateway})

	changed, err := paymentService.ReconcileOrder(context.Background(), 3, 7)
	if err != nil {
		t.Fatalf("reconcile order: %v", err)
	}
	if changed {
		t.Fatal("not-due payment reported a change")
	}
}

func TestPaymentServiceReconcileDueContinuesAfterFailure(t *testing.T) {
	first := reconciliationTarget()
	second := reconciliationTarget()
	second.PaymentNo = uuid.NewString()
	second.ProviderTransactionID = uuid.NewString()
	second.OrderID = 8
	applyCalls := 0
	rescheduleCalls := 0
	stopCalls := 0
	remaining := []*model.ReconciliationTarget{first, second}
	repository := &repositoryStub{
		claimDue: func(
			_ context.Context,
			lease time.Duration,
		) (*model.ReconciliationTarget, error) {
			if lease <= 0 {
				t.Fatalf("claim due lease = %s", lease)
			}
			if len(remaining) == 0 {
				return nil, nil
			}
			target := remaining[0]
			remaining = remaining[1:]
			return target, nil
		},
		reschedule: func(context.Context, string, time.Time, string) error {
			rescheduleCalls++
			return nil
		},
		applyPaidCallback: func(
			context.Context,
			model.PaidCallback,
		) (*model.Payment, error) {
			applyCalls++
			return &model.Payment{PaymentNo: second.PaymentNo}, nil
		},
		stop: func(context.Context, string, string) error {
			stopCalls++
			return nil
		},
	}
	gateway := gatewayStub{get: func(
		_ context.Context,
		providerPaymentNo string,
	) (*model.ProviderPaymentResult, error) {
		if providerPaymentNo == first.ProviderTransactionID {
			return nil, apperr.ErrPaymentProviderUnavailable
		}
		return &model.ProviderPaymentResult{
			PaymentNo:   second.ProviderTransactionID,
			MerchantNo:  second.PaymentNo,
			Status:      "paid",
			AmountCents: second.AmountCents,
			Currency:    model.CurrencyCNY,
			PaidAt:      time.Now(),
		}, nil
	}}
	paymentService := service.NewPaymentService(repository, service.Config{Gateway: gateway})

	err := paymentService.ReconcileDue(context.Background(), 10)
	if !errors.Is(err, apperr.ErrPaymentProviderUnavailable) {
		t.Fatalf("error = %v, want %v", err, apperr.ErrPaymentProviderUnavailable)
	}
	if applyCalls != 1 || rescheduleCalls != 1 || stopCalls != 1 {
		t.Fatalf(
			"apply/reschedule/stop calls = %d/%d/%d, want 1/1/1",
			applyCalls,
			rescheduleCalls,
			stopCalls,
		)
	}
}

func reconciliationTarget() *model.ReconciliationTarget {
	return &model.ReconciliationTarget{
		PaymentNo:             testPaymentNo,
		OrderID:               7,
		UserID:                3,
		ProviderTransactionID: testProviderNo,
		Status:                model.PaymentStatusPending,
		AmountCents:           3998,
		Attempts:              1,
	}
}

func validPaidCallback() model.PaidCallback {
	return model.PaidCallback{
		EventID:               testEventID,
		EventType:             "payment.paid",
		ProviderTransactionID: testProviderNo,
		PaymentNo:             testPaymentNo,
		AmountCents:           3998,
		Currency:              model.CurrencyCNY,
		PaidAt:                time.Now(),
	}
}

func stringPointer(value string) *string {
	return &value
}
