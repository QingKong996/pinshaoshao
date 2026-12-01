package interfaces

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"pinshaoshao/internal/feature/payment/domain"

	"github.com/gin-gonic/gin"
)

const operationsTestPaymentNo = "4f2614df-f674-4b5e-a9e4-3fc5e7f62013"

type operationsServiceStub struct {
	retryReconciliation  func(context.Context, string) error
	retryRefund          func(context.Context, string) error
	retryDuplicateRefund func(context.Context, string, int64) error
}

func (s operationsServiceStub) RetryReconciliation(
	ctx context.Context,
	paymentNo string,
) error {
	return s.retryReconciliation(ctx, paymentNo)
}

func (s operationsServiceStub) RetryRefund(
	ctx context.Context,
	paymentNo string,
) error {
	return s.retryRefund(ctx, paymentNo)
}

func (s operationsServiceStub) RetryDuplicateRefund(ctx context.Context, paymentNo string, eventID int64) error {
	return s.retryDuplicateRefund(ctx, paymentNo, eventID)
}

func TestOperationsRoutesRequireConfiguredToken(t *testing.T) {
	router := newOperationsTestRouter(operationsServiceStub{
		retryReconciliation: func(context.Context, string) error { return nil },
		retryRefund:         func(context.Context, string) error { return nil },
	}, "ops-secret")

	for _, authorization := range []string{"", "Bearer wrong", "Basic ops-secret"} {
		rec := doOperationsRequest(
			router,
			"/internal/payments/"+operationsTestPaymentNo+"/refund-retry",
			authorization,
		)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusUnauthorized, rec.Body.String())
		}
		if !strings.Contains(rec.Body.String(), opsUnauthorizedMessage) {
			t.Fatalf("body = %s, want unauthorized message", rec.Body.String())
		}
	}
}

func TestOperationsRoutesScheduleRetries(t *testing.T) {
	var reconciledPaymentNo string
	var refundedPaymentNo string
	router := newOperationsTestRouter(operationsServiceStub{
		retryReconciliation: func(_ context.Context, paymentNo string) error {
			reconciledPaymentNo = paymentNo
			return nil
		},
		retryRefund: func(_ context.Context, paymentNo string) error {
			refundedPaymentNo = paymentNo
			return nil
		},
	}, "ops-secret")

	rec := doOperationsRequest(
		router,
		"/internal/payments/"+operationsTestPaymentNo+"/reconciliation-retry",
		"Bearer ops-secret",
	)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("reconciliation status = %d, want %d, body = %s", rec.Code, http.StatusAccepted, rec.Body.String())
	}
	rec = doOperationsRequest(
		router,
		"/internal/payments/"+operationsTestPaymentNo+"/refund-retry",
		"Bearer ops-secret",
	)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("refund status = %d, want %d, body = %s", rec.Code, http.StatusAccepted, rec.Body.String())
	}
	if reconciledPaymentNo != operationsTestPaymentNo || refundedPaymentNo != operationsTestPaymentNo {
		t.Fatalf("payment numbers = %q/%q", reconciledPaymentNo, refundedPaymentNo)
	}
}

func TestOperationsRoutesMapRecoveryErrors(t *testing.T) {
	router := newOperationsTestRouter(operationsServiceStub{
		retryReconciliation: func(context.Context, string) error {
			return domain.ErrPaymentConflict
		},
		retryRefund: func(context.Context, string) error {
			return domain.ErrRefundNotFound
		},
	}, "ops-secret")

	rec := doOperationsRequest(
		router,
		"/internal/payments/"+operationsTestPaymentNo+"/reconciliation-retry",
		"Bearer ops-secret",
	)
	if rec.Code != http.StatusConflict {
		t.Fatalf("reconciliation status = %d, want %d, body = %s", rec.Code, http.StatusConflict, rec.Body.String())
	}

	rec = doOperationsRequest(
		router,
		"/internal/payments/"+operationsTestPaymentNo+"/refund-retry",
		"Bearer ops-secret",
	)
	if rec.Code != http.StatusNotFound ||
		!strings.Contains(rec.Body.String(), domain.ErrRefundNotFound.Error()) {
		t.Fatalf("refund status/body = %d/%s, want 404 with refund not found", rec.Code, rec.Body.String())
	}
}

func TestOperationsRoutesRetryDuplicateRefund(t *testing.T) {
	var calls int
	router := newOperationsTestRouter(operationsServiceStub{
		retryDuplicateRefund: func(_ context.Context, paymentNo string, eventID int64) error {
			calls++
			if paymentNo != operationsTestPaymentNo || eventID != 42 {
				t.Fatalf("retry target = %q/%d", paymentNo, eventID)
			}
			return nil
		},
	}, "ops-secret")
	path := "/internal/payments/" + operationsTestPaymentNo + "/duplicate-refunds/"
	for _, testCase := range []struct {
		suffix        string
		authorization string
		wantStatus    int
	}{
		{"42/retry", "", http.StatusUnauthorized},
		{"0/retry", "Bearer ops-secret", http.StatusBadRequest},
		{"42/retry", "Bearer ops-secret", http.StatusAccepted},
	} {
		rec := doOperationsRequest(router, path+testCase.suffix, testCase.authorization)
		if rec.Code != testCase.wantStatus {
			t.Fatalf("status = %d, want %d, body = %s", rec.Code, testCase.wantStatus, rec.Body.String())
		}
	}
	if calls != 1 {
		t.Fatalf("retry calls = %d, want 1", calls)
	}
}

func newOperationsTestRouter(service OperationsService, token string) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	operations := router.Group("/internal/payments")
	operations.Use(OpsAuthMiddleware(token))
	controller := NewOperationsController(service)
	operations.POST("/:paymentNo/reconciliation-retry", controller.RetryReconciliation)
	operations.POST("/:paymentNo/refund-retry", controller.RetryRefund)
	operations.POST("/:paymentNo/duplicate-refunds/:eventID/retry", controller.RetryDuplicateRefund)
	return router
}

func doOperationsRequest(router http.Handler, path, authorization string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, path, nil)
	if authorization != "" {
		request.Header.Set("Authorization", authorization)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, request)
	return rec
}
