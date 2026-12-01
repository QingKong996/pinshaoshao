package service_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	cancelport "pinshaoshao/internal/coordination/cancellation/port"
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

type noopTransactor struct{}

func (noopTransactor) WithinTx(
	ctx context.Context,
	fn func(context.Context) error,
) error {
	return fn(ctx)
}

type repositoryStub struct {
	createPending              func(context.Context, string, int, int64) (*model.Payment, error)
	getByOrderForUpdate        func(context.Context, int) (*model.Payment, error)
	getByPaymentNo             func(context.Context, string, bool) (*model.Payment, error)
	getForUser                 func(context.Context, int, string) (*model.Payment, error)
	getForOrder                func(context.Context, int, int) (*model.Payment, error)
	markProviderCreateAttempt  func(context.Context, int64, time.Time) error
	setProviderTransaction     func(context.Context, string, string) error
	enqueueProviderClose       func(context.Context, string, string) error
	enqueueProviderCloseByID   func(context.Context, int64, string, string) error
	savePaid                   func(context.Context, *model.Payment) error
	ensureCancelledRefund      func(context.Context, *model.Payment) (*model.Refund, error)
	enqueueDuplicateRefund     func(context.Context, model.DuplicateRefund) error
	attachRefund               func(context.Context, *model.Payment) error
	prepareLatePayment         func(context.Context, string, string) error
	getProviderCloseTargetUser func(context.Context, int, int) (*model.ProviderCloseTarget, error)
	getProviderCloseTarget     func(context.Context, int) (*model.ProviderCloseTarget, error)
	saveClosed                 func(context.Context, *model.Payment, bool) error
	claimForOrder              func(context.Context, int, int, time.Duration) (*model.ReconciliationTarget, error)
	claimDue                   func(context.Context, time.Duration) (*model.ReconciliationTarget, error)
	reschedule                 func(context.Context, string, time.Time, string) error
	stop                       func(context.Context, string, string) error
}

func (s *repositoryStub) CreatePending(
	ctx context.Context,
	paymentNo string,
	orderID int,
	amountCents int64,
) (*model.Payment, error) {
	if s.createPending == nil {
		return nil, errors.New("unexpected CreatePending call")
	}
	return s.createPending(ctx, paymentNo, orderID, amountCents)
}

func (s *repositoryStub) GetByOrderForUpdate(
	ctx context.Context,
	orderID int,
) (*model.Payment, error) {
	if s.getByOrderForUpdate == nil {
		return nil, apperr.ErrPaymentNotFound
	}
	return s.getByOrderForUpdate(ctx, orderID)
}

func (s *repositoryStub) GetByPaymentNo(
	ctx context.Context,
	paymentNo string,
	forUpdate bool,
) (*model.Payment, error) {
	if s.getByPaymentNo == nil {
		return nil, apperr.ErrPaymentNotFound
	}
	return s.getByPaymentNo(ctx, paymentNo, forUpdate)
}

func (s *repositoryStub) GetForUser(
	ctx context.Context,
	userID int,
	paymentNo string,
) (*model.Payment, error) {
	if s.getForUser == nil {
		return nil, apperr.ErrPaymentNotFound
	}
	return s.getForUser(ctx, userID, paymentNo)
}

func (s *repositoryStub) GetForOrder(
	ctx context.Context,
	userID int,
	orderID int,
) (*model.Payment, error) {
	if s.getForOrder == nil {
		return nil, apperr.ErrPaymentNotFound
	}
	return s.getForOrder(ctx, userID, orderID)
}

func (s *repositoryStub) MarkProviderCreateAttempted(
	ctx context.Context,
	paymentID int64,
	nextReconciliationAt time.Time,
) error {
	if s.markProviderCreateAttempt == nil {
		return nil
	}
	return s.markProviderCreateAttempt(ctx, paymentID, nextReconciliationAt)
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

func (s *repositoryStub) EnqueueProviderCloseByID(
	ctx context.Context,
	paymentID int64,
	paymentNo string,
	providerTransactionID string,
) error {
	if s.enqueueProviderCloseByID == nil {
		return nil
	}
	return s.enqueueProviderCloseByID(
		ctx,
		paymentID,
		paymentNo,
		providerTransactionID,
	)
}

func (s *repositoryStub) SavePaid(
	ctx context.Context,
	payment *model.Payment,
) error {
	if s.savePaid == nil {
		return nil
	}
	return s.savePaid(ctx, payment)
}

func (s *repositoryStub) EnsureCancelledRefund(
	ctx context.Context,
	payment *model.Payment,
) (*model.Refund, error) {
	if s.ensureCancelledRefund == nil {
		return nil, nil
	}
	return s.ensureCancelledRefund(ctx, payment)
}

func (s *repositoryStub) EnqueueDuplicateRefund(
	ctx context.Context,
	refund model.DuplicateRefund,
) error {
	if s.enqueueDuplicateRefund == nil {
		return nil
	}
	return s.enqueueDuplicateRefund(ctx, refund)
}

func (s *repositoryStub) AttachRefund(
	ctx context.Context,
	payment *model.Payment,
) error {
	if s.attachRefund == nil {
		return nil
	}
	return s.attachRefund(ctx, payment)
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
	if s.getProviderCloseTargetUser == nil {
		return nil, nil
	}
	return s.getProviderCloseTargetUser(ctx, userID, orderID)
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

func (s *repositoryStub) SaveClosed(
	ctx context.Context,
	payment *model.Payment,
	stopReconciliation bool,
) error {
	if s.saveClosed == nil {
		return nil
	}
	return s.saveClosed(ctx, payment, stopReconciliation)
}

func (s *repositoryStub) ClaimReconciliationForOrder(
	ctx context.Context,
	userID int,
	orderID int,
	lease time.Duration,
) (*model.ReconciliationTarget, error) {
	if s.claimForOrder == nil {
		return nil, nil
	}
	return s.claimForOrder(ctx, userID, orderID, lease)
}

func (s *repositoryStub) ClaimDueReconciliation(
	ctx context.Context,
	lease time.Duration,
) (*model.ReconciliationTarget, error) {
	if s.claimDue == nil {
		return nil, nil
	}
	return s.claimDue(ctx, lease)
}

func (s *repositoryStub) RescheduleReconciliation(
	ctx context.Context,
	paymentNo string,
	nextAt time.Time,
	lastError string,
) error {
	if s.reschedule == nil {
		return nil
	}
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
	if s.create == nil {
		return nil, errors.New("unexpected CreatePayment call")
	}
	return s.create(ctx, input)
}

func (s gatewayStub) GetPayment(
	ctx context.Context,
	providerPaymentNo string,
) (*model.ProviderPaymentResult, error) {
	if s.get == nil {
		return nil, errors.New("unexpected GetPayment call")
	}
	return s.get(ctx, providerPaymentNo)
}

func (s gatewayStub) GetPaymentByMerchantNo(
	ctx context.Context,
	merchantOrderNo string,
) (*model.ProviderPaymentResult, error) {
	if s.getByMerchantNo == nil {
		return nil, errors.New("unexpected GetPaymentByMerchantNo call")
	}
	return s.getByMerchantNo(ctx, merchantOrderNo)
}

func (s gatewayStub) ClosePayment(ctx context.Context, providerPaymentNo string) error {
	if s.closePayment == nil {
		return errors.New("unexpected ClosePayment call")
	}
	return s.closePayment(ctx, providerPaymentNo)
}

type orderLifecycleStub struct {
	lock   func(context.Context, int, int) (*paymentport.Order, error)
	settle func(context.Context, int, time.Time) (paymentport.OrderStatus, error)
}

func (s *orderLifecycleStub) LockForPayment(
	ctx context.Context,
	userID int,
	orderID int,
) (*paymentport.Order, error) {
	return s.lock(ctx, userID, orderID)
}

func (s *orderLifecycleStub) SettlePayment(
	ctx context.Context,
	orderID int,
	paidAt time.Time,
) (paymentport.OrderStatus, error) {
	return s.settle(ctx, orderID, paidAt)
}

type orderCancellerStub struct {
	cancel       func(context.Context, int, int) error
	cancelClosed func(context.Context, int, int) (bool, error)
}

func (s orderCancellerStub) CancelForPayment(ctx context.Context, userID int, orderID int) error {
	if s.cancel == nil {
		return nil
	}
	return s.cancel(ctx, userID, orderID)
}

func (s orderCancellerStub) CancelForClosedPayment(
	ctx context.Context,
	userID int,
	orderID int,
) (bool, error) {
	if s.cancelClosed == nil {
		return false, nil
	}
	return s.cancelClosed(ctx, userID, orderID)
}

type orderExpirerStub struct {
	expire func(context.Context, int) error
}

func (s orderExpirerStub) ExpireForLatePayment(ctx context.Context, orderID int) error {
	if s.expire == nil {
		return nil
	}
	return s.expire(ctx, orderID)
}

func TestPaymentServiceCreate(t *testing.T) {
	ctx := context.Background()
	expiresAt := time.Now().Add(20 * time.Minute).UTC()
	orders := &orderLifecycleStub{
		lock: func(
			_ context.Context,
			userID int,
			orderID int,
		) (*paymentport.Order, error) {
			if userID != 3 || orderID != 7 {
				t.Fatalf("arguments = %d/%d, want 3/7", userID, orderID)
			}
			return &paymentport.Order{
				ID:               7,
				UserID:           3,
				Status:           paymentport.OrderStatusPendingPayment,
				TotalAmountCents: 3998,
				ExpiresAt:        expiresAt,
			}, nil
		},
	}
	repository := &repositoryStub{
		getByOrderForUpdate: func(context.Context, int) (*model.Payment, error) {
			return nil, apperr.ErrPaymentNotFound
		},
		createPending: func(
			_ context.Context,
			paymentNo string,
			orderID int,
			amountCents int64,
		) (*model.Payment, error) {
			if _, err := uuid.Parse(paymentNo); err != nil {
				t.Fatalf("payment number = %q: %v", paymentNo, err)
			}
			if orderID != 7 || amountCents != 3998 {
				t.Fatalf("order/amount = %d/%d, want 7/3998", orderID, amountCents)
			}
			return &model.Payment{
				ID:             1,
				PaymentNo:      paymentNo,
				OrderID:        orderID,
				Status:         model.PaymentStatusPending,
				AmountCents:    amountCents,
				OrderExpiresAt: expiresAt,
			}, nil
		},
	}
	paymentService := service.NewPaymentService(
		repository,
		noopTransactor{},
		service.Config{Orders: orders},
	)

	got, created, err := paymentService.Create(ctx, 3, 7)
	if err != nil {
		t.Fatalf("create payment: %v", err)
	}
	if !created || got.OrderID != 7 || got.AmountCents != 3998 {
		t.Fatalf("payment/created = %+v/%t", got, created)
	}
}

func TestPaymentServicePayCreatesProviderSession(t *testing.T) {
	ctx := context.Background()
	expiresAt := time.Now().Add(20 * time.Minute).UTC()
	payment := &model.Payment{
		ID:          1,
		PaymentNo:   testPaymentNo,
		OrderID:     7,
		Status:      model.PaymentStatusPending,
		AmountCents: 3998,
	}
	updated := &model.Payment{
		ID:                    1,
		PaymentNo:             testPaymentNo,
		OrderID:               7,
		Status:                model.PaymentStatusPending,
		AmountCents:           3998,
		ProviderTransactionID: stringPointer(testProviderNo),
	}
	markAttempted := 0
	repository := &repositoryStub{
		getByPaymentNo: func(
			context.Context,
			string,
			bool,
		) (*model.Payment, error) {
			return payment, nil
		},
		markProviderCreateAttempt: func(context.Context, int64, time.Time) error {
			markAttempted++
			return nil
		},
		setProviderTransaction: func(
			_ context.Context,
			paymentNo string,
			providerNo string,
		) error {
			if paymentNo != testPaymentNo || providerNo != testProviderNo {
				t.Fatalf("provider transaction = %q/%q", paymentNo, providerNo)
			}
			return nil
		},
		getForUser: func(context.Context, int, string) (*model.Payment, error) {
			return updated, nil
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
			ExpiresAt:   expiresAt,
		}, nil
	}}
	orders := &orderLifecycleStub{
		lock: func(context.Context, int, int) (*paymentport.Order, error) {
			return &paymentport.Order{
				ID:               7,
				UserID:           3,
				Status:           paymentport.OrderStatusPendingPayment,
				TotalAmountCents: 3998,
				ExpiresAt:        expiresAt,
			}, nil
		},
	}
	paymentService := service.NewPaymentService(
		repository,
		noopTransactor{},
		service.Config{
			Gateway:       gateway,
			Orders:        orders,
			NotifyURL:     testWebhookTarget,
			ReturnURLBase: "http://localhost:5173",
		},
	)

	session, err := paymentService.Pay(ctx, 3, testPaymentNo)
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
	if !gatewayInput.ExpiresAt.Equal(expiresAt) {
		t.Fatalf("gateway absolute expiry = %s, want %s", gatewayInput.ExpiresAt, expiresAt)
	}
	if markAttempted != 1 ||
		session.Payment != updated ||
		session.CheckoutURL == "" {
		t.Fatalf(
			"attempted/session = %d/%+v",
			markAttempted,
			session,
		)
	}
}

func TestPaymentServicePayReopensProviderSessionInFinalMinute(t *testing.T) {
	for _, testCase := range []struct {
		name       string
		providerNo *string
		attempted  bool
		lookupNo   string
		lookupErr  error
		wantErr    error
	}{
		{name: "known provider transaction", providerNo: stringPointer(testProviderNo), attempted: true},
		{name: "provider create response was lost", attempted: true},
		{name: "provider payment does not exist", attempted: true, lookupErr: apperr.ErrPaymentProviderNotFound, wantErr: apperr.ErrOrderNotPayable},
		{name: "no prior provider attempt", wantErr: apperr.ErrOrderNotPayable},
		{name: "lookup returns a different transaction", providerNo: stringPointer(testProviderNo), attempted: true, lookupNo: testEventID, wantErr: apperr.ErrPaymentProviderInvalid},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			payment := &model.Payment{
				ID:                    1,
				PaymentNo:             testPaymentNo,
				OrderID:               7,
				ProviderTransactionID: testCase.providerNo,
				Status:                model.PaymentStatusPending,
				AmountCents:           3998,
			}
			if testCase.attempted {
				attemptedAt := time.Now().Add(-time.Minute)
				payment.ProviderCreateAttemptedAt = &attemptedAt
			}
			const checkoutURL = "http://localhost:8080/mockpay/checkout/" + testProviderNo
			lookupNo := testCase.lookupNo
			if lookupNo == "" {
				lookupNo = testProviderNo
			}
			var lookupCalls int
			lookup := func() (*model.ProviderPaymentResult, error) {
				lookupCalls++
				return &model.ProviderPaymentResult{
					PaymentNo:   lookupNo,
					MerchantNo:  testPaymentNo,
					Status:      "pending",
					AmountCents: 3998,
					Currency:    model.CurrencyCNY,
					CheckoutURL: checkoutURL,
					ExpiresAt:   time.Now().Add(20 * time.Second),
				}, testCase.lookupErr
			}
			repository := &repositoryStub{
				getByPaymentNo: func(context.Context, string, bool) (*model.Payment, error) { return payment, nil },
				getForUser:     func(context.Context, int, string) (*model.Payment, error) { return payment, nil },
				markProviderCreateAttempt: func(context.Context, int64, time.Time) error {
					t.Fatal("must not mark a new provider attempt in the final minute")
					return nil
				},
			}
			paymentService := service.NewPaymentService(repository, noopTransactor{}, service.Config{
				Orders: &orderLifecycleStub{lock: func(context.Context, int, int) (*paymentport.Order, error) {
					return &paymentport.Order{
						Status:    paymentport.OrderStatusPendingPayment,
						ExpiresAt: time.Now().Add(30 * time.Second),
					}, nil
				}},
				Gateway: gatewayStub{
					create: func(context.Context, model.ProviderPaymentRequest) (*model.ProviderPaymentResult, error) {
						t.Fatal("must not create a provider session in the final minute")
						return nil, nil
					},
					get: func(_ context.Context, providerNo string) (*model.ProviderPaymentResult, error) {
						if testCase.providerNo == nil || providerNo != *testCase.providerNo {
							t.Fatalf("unexpected provider lookup: %q", providerNo)
						}
						return lookup()
					},
					getByMerchantNo: func(_ context.Context, merchantNo string) (*model.ProviderPaymentResult, error) {
						if testCase.providerNo != nil || merchantNo != testPaymentNo {
							t.Fatalf("unexpected merchant lookup: %q", merchantNo)
						}
						return lookup()
					},
				},
			})

			session, err := paymentService.Pay(context.Background(), 3, testPaymentNo)
			if !errors.Is(err, testCase.wantErr) {
				t.Fatalf("pay error = %v, want %v", err, testCase.wantErr)
			}
			if err == nil && (session == nil || session.CheckoutURL != checkoutURL) {
				t.Fatalf("session = %+v, want existing checkout URL", session)
			}
			if (testCase.attempted && lookupCalls != 1) || (!testCase.attempted && lookupCalls != 0) {
				t.Fatalf("provider lookups = %d, prior attempt = %v", lookupCalls, testCase.attempted)
			}
		})
	}
}

func TestPaymentServicePaySettlesPaidProviderImmediately(t *testing.T) {
	ctx := context.Background()
	paidAt := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	payment := &model.Payment{
		ID:          1,
		PaymentNo:   testPaymentNo,
		OrderID:     7,
		Status:      model.PaymentStatusPending,
		AmountCents: 3998,
	}
	stopCalls := 0
	repository := &repositoryStub{
		getByPaymentNo: func(
			context.Context,
			string,
			bool,
		) (*model.Payment, error) {
			return payment, nil
		},
		stop: func(_ context.Context, paymentNo string, lastError string) error {
			stopCalls++
			if paymentNo != testPaymentNo || lastError != "" {
				t.Fatalf("stop = %q/%q", paymentNo, lastError)
			}
			return nil
		},
	}
	orders := &orderLifecycleStub{
		lock: func(context.Context, int, int) (*paymentport.Order, error) {
			return &paymentport.Order{
				ID:               7,
				UserID:           3,
				Status:           paymentport.OrderStatusPendingPayment,
				TotalAmountCents: 3998,
				ExpiresAt:        time.Now().Add(20 * time.Minute),
			}, nil
		},
		settle: func(
			context.Context,
			int,
			time.Time,
		) (paymentport.OrderStatus, error) {
			return paymentport.OrderStatusPaid, nil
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
	paymentService := service.NewPaymentService(
		repository,
		noopTransactor{},
		service.Config{Gateway: gateway, Orders: orders},
	)

	session, err := paymentService.Pay(ctx, 3, testPaymentNo)
	if err != nil {
		t.Fatalf("pay payment: %v", err)
	}
	if session.Payment.Status != model.PaymentStatusSucceeded ||
		session.Payment.ProviderTransactionID == nil ||
		*session.Payment.ProviderTransactionID != testProviderNo ||
		session.CheckoutURL != "" ||
		stopCalls != 1 {
		t.Fatalf("session/stop = %+v/%d, want paid/1", session, stopCalls)
	}
}

func TestPaymentServicePayRejectsMismatchedProviderResponse(t *testing.T) {
	payment := &model.Payment{
		ID:          1,
		PaymentNo:   testPaymentNo,
		OrderID:     7,
		Status:      model.PaymentStatusPending,
		AmountCents: 3998,
	}
	repository := &repositoryStub{
		getByPaymentNo: func(
			context.Context,
			string,
			bool,
		) (*model.Payment, error) {
			return payment, nil
		},
		setProviderTransaction: func(context.Context, string, string) error {
			t.Fatal("provider transaction must not be stored for an invalid response")
			return nil
		},
	}
	orders := &orderLifecycleStub{
		lock: func(context.Context, int, int) (*paymentport.Order, error) {
			return &paymentport.Order{
				ID:               7,
				Status:           paymentport.OrderStatusPendingPayment,
				TotalAmountCents: 3998,
				ExpiresAt:        time.Now().Add(20 * time.Minute),
			}, nil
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
	paymentService := service.NewPaymentService(
		repository,
		noopTransactor{},
		service.Config{Gateway: gateway, Orders: orders},
	)

	_, err := paymentService.Pay(context.Background(), 3, testPaymentNo)
	if !errors.Is(err, apperr.ErrPaymentProviderInvalid) {
		t.Fatalf("error = %v, want %v", err, apperr.ErrPaymentProviderInvalid)
	}
}

func TestPaymentServicePayRejectsProviderExpiryAfterOrder(t *testing.T) {
	payment := &model.Payment{
		ID:          1,
		PaymentNo:   testPaymentNo,
		OrderID:     7,
		Status:      model.PaymentStatusPending,
		AmountCents: 3998,
	}
	orderExpiresAt := time.Now().Add(20 * time.Minute)
	var closedProviderNo string
	repository := &repositoryStub{
		getByPaymentNo: func(
			context.Context,
			string,
			bool,
		) (*model.Payment, error) {
			return payment, nil
		},
	}
	orders := &orderLifecycleStub{
		lock: func(context.Context, int, int) (*paymentport.Order, error) {
			return &paymentport.Order{
				ID:               7,
				Status:           paymentport.OrderStatusPendingPayment,
				TotalAmountCents: 3998,
				ExpiresAt:        orderExpiresAt,
			}, nil
		},
	}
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
				ExpiresAt:   orderExpiresAt.Add(time.Second),
			}, nil
		},
		closePayment: func(_ context.Context, providerNo string) error {
			closedProviderNo = providerNo
			return nil
		},
	}
	paymentService := service.NewPaymentService(
		repository,
		noopTransactor{},
		service.Config{Gateway: gateway, Orders: orders},
	)

	_, err := paymentService.Pay(context.Background(), 3, testPaymentNo)
	if !errors.Is(err, apperr.ErrOrderNotPayable) {
		t.Fatalf("error = %v, want %v", err, apperr.ErrOrderNotPayable)
	}
	if closedProviderNo != testProviderNo {
		t.Fatalf("closed provider payment = %q, want %q", closedProviderNo, testProviderNo)
	}
}

func TestPaymentServiceHandlePaidCallbackSettlesPayment(t *testing.T) {
	ctx := context.Background()
	payment := &model.Payment{
		ID:          1,
		PaymentNo:   testPaymentNo,
		OrderID:     7,
		Status:      model.PaymentStatusPending,
		AmountCents: 3998,
	}
	saveCalls := 0
	repository := &repositoryStub{
		getByPaymentNo: func(
			context.Context,
			string,
			bool,
		) (*model.Payment, error) {
			return payment, nil
		},
		savePaid: func(_ context.Context, got *model.Payment) error {
			saveCalls++
			if got.Status != model.PaymentStatusSucceeded {
				t.Fatalf("saved status = %s, want succeeded", got.Status)
			}
			return nil
		},
	}
	orders := &orderLifecycleStub{
		settle: func(
			context.Context,
			int,
			time.Time,
		) (paymentport.OrderStatus, error) {
			return paymentport.OrderStatusPaid, nil
		},
	}
	paymentService := service.NewPaymentService(
		repository,
		noopTransactor{},
		service.Config{Orders: orders},
	)

	got, err := paymentService.HandlePaidCallback(ctx, validPaidCallback())
	if err != nil {
		t.Fatalf("handle paid callback: %v", err)
	}
	if got.Status != model.PaymentStatusSucceeded ||
		got.ProviderTransactionID == nil ||
		*got.ProviderTransactionID != testProviderNo ||
		saveCalls != 1 {
		t.Fatalf("payment/save calls = %+v/%d", got, saveCalls)
	}
}

func TestPaymentServiceHandlePaidCallbackRejectsInvalidCallback(t *testing.T) {
	paymentService := service.NewPaymentService(
		&repositoryStub{},
		noopTransactor{},
		service.Config{},
	)
	callback := validPaidCallback()
	callback.EventType = "payment.other"

	_, err := paymentService.HandlePaidCallback(context.Background(), callback)
	if !errors.Is(err, apperr.ErrInvalidCallback) {
		t.Fatalf("error = %v, want %v", err, apperr.ErrInvalidCallback)
	}
}

func TestPaymentServiceHandleLatePaidCallbackRejectsMismatchedAmountBeforeExpiry(t *testing.T) {
	callback := validPaidCallback()
	payment := &model.Payment{
		ID:          1,
		OrderID:     7,
		PaymentNo:   testPaymentNo,
		Status:      model.PaymentStatusPending,
		AmountCents: callback.AmountCents + 1,
	}
	repository := &repositoryStub{
		getByPaymentNo: func(context.Context, string, bool) (*model.Payment, error) { return payment, nil },
		prepareLatePayment: func(context.Context, string, string) error {
			t.Fatal("must not bind the provider transaction for a mismatched amount")
			return nil
		},
	}
	settleCalls := 0
	paymentService := service.NewPaymentService(repository, noopTransactor{}, service.Config{
		Orders: &orderLifecycleStub{settle: func(context.Context, int, time.Time) (paymentport.OrderStatus, error) {
			settleCalls++
			return "", &paymentport.OrderExpiredError{OrderID: payment.OrderID}
		}},
		OrderExpirer: orderExpirerStub{expire: func(context.Context, int) error {
			t.Fatal("must not expire the order for a mismatched amount")
			return nil
		}},
	})

	_, err := paymentService.HandlePaidCallback(context.Background(), callback)
	if !errors.Is(err, apperr.ErrPaymentConflict) || settleCalls != 0 {
		t.Fatalf("settlement calls/error = %d/%v, want 0/%v", settleCalls, err, apperr.ErrPaymentConflict)
	}
}

func TestPaymentServiceHandleExpiredPaidCallbackUsesLatePaymentFlow(t *testing.T) {
	ctx := context.Background()
	payment := &model.Payment{
		ID:          1,
		PaymentNo:   testPaymentNo,
		OrderID:     7,
		Status:      model.PaymentStatusPending,
		AmountCents: 3998,
	}
	settleCalls := 0
	prepareCalls := 0
	expireCalls := 0
	repository := &repositoryStub{
		getByPaymentNo: func(
			context.Context,
			string,
			bool,
		) (*model.Payment, error) {
			return payment, nil
		},
		prepareLatePayment: func(_ context.Context, paymentNo string, providerNo string) error {
			prepareCalls++
			if paymentNo != testPaymentNo || providerNo != testProviderNo {
				t.Fatalf("late payment = %q/%q", paymentNo, providerNo)
			}
			return nil
		},
	}
	orders := &orderLifecycleStub{
		settle: func(
			context.Context,
			int,
			time.Time,
		) (paymentport.OrderStatus, error) {
			settleCalls++
			if settleCalls == 1 {
				return "", &paymentport.OrderExpiredError{OrderID: 7}
			}
			return paymentport.OrderStatusPaid, nil
		},
	}
	paymentService := service.NewPaymentService(
		repository,
		noopTransactor{},
		service.Config{
			Orders: orders,
			OrderExpirer: orderExpirerStub{expire: func(_ context.Context, orderID int) error {
				expireCalls++
				if orderID != 7 {
					t.Fatalf("order ID = %d, want 7", orderID)
				}
				return nil
			}},
		},
	)

	if _, err := paymentService.HandlePaidCallback(ctx, validPaidCallback()); err != nil {
		t.Fatalf("handle paid callback: %v", err)
	}
	if settleCalls != 2 || prepareCalls != 1 || expireCalls != 1 {
		t.Fatalf("settle/prepare/expire = %d/%d/%d, want 2/1/1", settleCalls, prepareCalls, expireCalls)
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
	paymentService := service.NewPaymentService(
		repository,
		noopTransactor{},
		service.Config{
			OrderCanceller: orderCancellerStub{cancel: func(
				_ context.Context,
				userID int,
				orderID int,
			) error {
				cancelledUserID = userID
				cancelledOrderID = orderID
				return nil
			}},
		},
	)

	got, err := paymentService.Close(context.Background(), 3, testPaymentNo)
	if err != nil {
		t.Fatalf("close payment: %v", err)
	}
	if got != closed || cancelledUserID != 3 || cancelledOrderID != 7 {
		t.Fatalf("result/order = %+v/%d/%d, want %+v/3/7", got, cancelledUserID, cancelledOrderID, closed)
	}
}

func TestPaymentServiceCloseMapsOrderCancellationErrors(t *testing.T) {
	repository := &repositoryStub{
		getForUser: func(context.Context, int, string) (*model.Payment, error) {
			return &model.Payment{PaymentNo: testPaymentNo, OrderID: 7, Status: model.PaymentStatusPending}, nil
		},
	}
	for _, testCase := range []struct {
		cancelErr error
		wantErr   error
	}{
		{cancelport.ErrOrderCannotCancel, apperr.ErrPaymentConflict},
		{cancelport.ErrPaymentProviderUnavailable, apperr.ErrPaymentProviderUnavailable},
	} {
		t.Run(testCase.wantErr.Error(), func(t *testing.T) {
			paymentService := service.NewPaymentService(repository, noopTransactor{}, service.Config{
				OrderCanceller: orderCancellerStub{cancel: func(context.Context, int, int) error {
					return fmt.Errorf("cancellation failed: %w", testCase.cancelErr)
				}},
			})
			_, err := paymentService.Close(context.Background(), 3, testPaymentNo)
			if !errors.Is(err, testCase.wantErr) {
				t.Fatalf("error = %v, want %v", err, testCase.wantErr)
			}
		})
	}
}

func TestPaymentServiceCloseForCancellation(t *testing.T) {
	providerNo := testProviderNo
	payment := &model.Payment{
		ID:                    1,
		PaymentNo:             testPaymentNo,
		OrderID:               7,
		Status:                model.PaymentStatusPending,
		ProviderTransactionID: &providerNo,
	}
	saveCalls := 0
	enqueueCalls := 0
	repository := &repositoryStub{
		getByOrderForUpdate: func(context.Context, int) (*model.Payment, error) {
			return payment, nil
		},
		saveClosed: func(
			_ context.Context,
			got *model.Payment,
			stopReconciliation bool,
		) error {
			saveCalls++
			if got.Status != model.PaymentStatusClosed || stopReconciliation {
				t.Fatalf("payment/stop = %+v/%t", got, stopReconciliation)
			}
			return nil
		},
		enqueueProviderCloseByID: func(
			_ context.Context,
			paymentID int64,
			paymentNo string,
			providerTransactionID string,
		) error {
			enqueueCalls++
			if paymentID != 1 || paymentNo != testPaymentNo ||
				providerTransactionID != providerNo {
				t.Fatalf(
					"close event = %d/%s/%s",
					paymentID,
					paymentNo,
					providerTransactionID,
				)
			}
			return nil
		},
	}
	paymentService := service.NewPaymentService(
		repository,
		noopTransactor{},
		service.Config{},
	)

	result, err := paymentService.CloseForCancellation(
		context.Background(),
		7,
		cancelport.CloseModeNormal,
	)
	if err != nil {
		t.Fatalf("close payment for order: %v", err)
	}
	if result == nil ||
		!result.Transitioned ||
		!result.ProviderCloseRequired ||
		saveCalls != 1 ||
		enqueueCalls != 1 {
		t.Fatalf(
			"result/save/enqueue calls = %+v/%d/%d",
			result,
			saveCalls,
			enqueueCalls,
		)
	}
}

func TestPaymentServiceReconcileOrderSettlesPaidPayment(t *testing.T) {
	ctx := context.Background()
	target := reconciliationTarget()
	paidAt := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	payment := &model.Payment{
		ID:          1,
		PaymentNo:   testPaymentNo,
		OrderID:     7,
		Status:      model.PaymentStatusPending,
		AmountCents: 3998,
	}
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
		getByPaymentNo: func(
			context.Context,
			string,
			bool,
		) (*model.Payment, error) {
			return payment, nil
		},
		stop: func(_ context.Context, paymentNo string, lastError string) error {
			stopCalls++
			if paymentNo != testPaymentNo || lastError != "" {
				t.Fatalf("stop arguments = %q/%q", paymentNo, lastError)
			}
			return nil
		},
	}
	orders := &orderLifecycleStub{
		settle: func(
			context.Context,
			int,
			time.Time,
		) (paymentport.OrderStatus, error) {
			return paymentport.OrderStatusPaid, nil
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
	paymentService := service.NewPaymentService(
		repository,
		noopTransactor{},
		service.Config{Gateway: gateway, Orders: orders},
	)

	changed, err := paymentService.ReconcileOrder(ctx, 3, 7)
	if err != nil {
		t.Fatalf("reconcile order: %v", err)
	}
	if !changed || stopCalls != 1 {
		t.Fatalf("changed/stop calls = %t/%d, want true/1", changed, stopCalls)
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
	paymentService := service.NewPaymentService(
		repository,
		noopTransactor{},
		service.Config{Gateway: gateway},
	)

	changed, err := paymentService.ReconcileOrder(context.Background(), 3, 7)
	if err != nil {
		t.Fatalf("reconcile order: %v", err)
	}
	if changed || rescheduleCalls != 1 {
		t.Fatalf("changed/reschedule calls = %t/%d, want false/1", changed, rescheduleCalls)
	}
}

func TestPaymentServiceReconcileOrderAllowsManualRetryAfterMaxAge(t *testing.T) {
	target := reconciliationTarget()
	target.CreatedAt = time.Now().Add(-8 * 24 * time.Hour)
	target.ManualRetry = true
	target.Attempts = 1

	rescheduleCalls := 0
	stopCalls := 0
	repository := &repositoryStub{
		claimForOrder: func(
			context.Context,
			int,
			int,
			time.Duration,
		) (*model.ReconciliationTarget, error) {
			return target, nil
		},
		reschedule: func(
			_ context.Context,
			paymentNo string,
			nextAt time.Time,
			lastError string,
		) error {
			rescheduleCalls++
			if paymentNo != testPaymentNo || !nextAt.After(time.Now()) ||
				lastError != apperr.ErrPaymentProviderUnavailable.Error() {
				t.Fatalf("reschedule arguments = %q/%s/%q", paymentNo, nextAt, lastError)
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
		return nil, apperr.ErrPaymentProviderUnavailable
	}}
	paymentService := service.NewPaymentService(
		repository,
		noopTransactor{},
		service.Config{Gateway: gateway},
	)

	_, err := paymentService.ReconcileOrder(context.Background(), 3, 7)
	if !errors.Is(err, apperr.ErrPaymentProviderUnavailable) {
		t.Fatalf("reconcile error = %v, want provider unavailable", err)
	}
	if rescheduleCalls != 1 || stopCalls != 0 {
		t.Fatalf("reschedule/stop calls = %d/%d, want 1/0", rescheduleCalls, stopCalls)
	}
}

func TestPaymentServiceCloseProviderSettlesPaidConflict(t *testing.T) {
	ctx := context.Background()
	paidAt := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	providerNo := testProviderNo
	payment := &model.Payment{
		ID:          1,
		PaymentNo:   testPaymentNo,
		OrderID:     7,
		Status:      model.PaymentStatusPending,
		AmountCents: 3998,
	}
	repository := &repositoryStub{
		getProviderCloseTargetUser: func(context.Context, int, int) (*model.ProviderCloseTarget, error) {
			return &model.ProviderCloseTarget{
				PaymentNo:             testPaymentNo,
				OrderID:               7,
				UserID:                3,
				Status:                model.PaymentStatusPending,
				OrderStatus:           string(paymentport.OrderStatusPendingPayment),
				AmountCents:           3998,
				ProviderTransactionID: &providerNo,
			}, nil
		},
		getByPaymentNo: func(
			context.Context,
			string,
			bool,
		) (*model.Payment, error) {
			return payment, nil
		},
	}
	orders := &orderLifecycleStub{
		settle: func(
			context.Context,
			int,
			time.Time,
		) (paymentport.OrderStatus, error) {
			return paymentport.OrderStatusPaid, nil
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
	paymentService := service.NewPaymentService(
		repository,
		noopTransactor{},
		service.Config{Gateway: gateway, Orders: orders},
	)

	outcome, err := paymentService.CloseProviderForUserOrder(ctx, 3, 7)
	if err != nil {
		t.Fatalf("close provider: %v", err)
	}
	if outcome != cancelport.ProviderCloseAlreadyPaid {
		t.Fatalf("outcome = %v, want AlreadyPaid", outcome)
	}
}

func TestPaymentServiceGetAndGetForOrder(t *testing.T) {
	ctx := context.Background()
	payment := &model.Payment{PaymentNo: testPaymentNo, OrderID: 7}
	repository := &repositoryStub{
		getForUser: func(_ context.Context, userID int, paymentNo string) (*model.Payment, error) {
			if userID != 3 || paymentNo != testPaymentNo {
				t.Fatalf("get user payment = %d/%q", userID, paymentNo)
			}
			return payment, nil
		},
		getForOrder: func(_ context.Context, userID int, orderID int) (*model.Payment, error) {
			if userID != 3 || orderID != 7 {
				t.Fatalf("get order payment = %d/%d", userID, orderID)
			}
			return payment, nil
		},
	}
	paymentService := service.NewPaymentService(
		repository,
		noopTransactor{},
		service.Config{},
	)

	got, err := paymentService.Get(ctx, 3, testPaymentNo)
	if err != nil || got != payment {
		t.Fatalf("get payment = %+v/%v", got, err)
	}
	got, err = paymentService.GetForOrder(ctx, 3, 7)
	if err != nil || got != payment {
		t.Fatalf("get order payment = %+v/%v", got, err)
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
