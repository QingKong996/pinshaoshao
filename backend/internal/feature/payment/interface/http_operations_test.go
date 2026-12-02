package interfaces

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"pinshaoshao/internal/feature/payment/application"
	"pinshaoshao/internal/feature/payment/domain"
	"pinshaoshao/internal/http/httpx"

	"github.com/gin-gonic/gin"
)

const operationsTestPaymentNo = "4f2614df-f674-4b5e-a9e4-3fc5e7f62013"

type operationsServiceStub struct {
	retryReconciliation  func(context.Context, string) error
	retryRefund          func(context.Context, string) error
	retryDuplicateRefund func(context.Context, string, int64) error
	listDeadRefunds      func(context.Context, int, int) ([]application.DeadDuplicateRefund, int64, error)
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

func (stub operationsServiceStub) ListDeadDuplicateRefunds(ctx context.Context, page int, pageSize int) ([]application.DeadDuplicateRefund, int64, error) {
	return stub.listDeadRefunds(ctx, page, pageSize)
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

func TestOperationsRoutesListDeadDuplicateRefunds(t *testing.T) {
	refund := application.DeadDuplicateRefund{
		EventID:               42,
		PaymentNo:             operationsTestPaymentNo,
		RefundNo:              "20bd16a9-2cc8-4896-b297-cd9e9108341d",
		ProviderTransactionID: "5fa95403-6b17-4332-b6c0-ff6c03d166d7",
		Attempts:              10,
		LastError:             "provider unavailable",
		DeadAt:                time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC),
	}
	var calls int
	router := newOperationsTestRouter(operationsServiceStub{
		listDeadRefunds: func(_ context.Context, page int, pageSize int) ([]application.DeadDuplicateRefund, int64, error) {
			calls++
			if page != 1 || pageSize != 10 {
				t.Fatalf("page/page size = %d/%d, want 1/10", page, pageSize)
			}
			return []application.DeadDuplicateRefund{refund}, 1, nil
		},
	}, "ops-secret")

	for _, testCase := range []struct {
		query         string
		authorization string
		wantStatus    int
	}{
		{"", "", http.StatusUnauthorized},
		{"?page=invalid", "Bearer ops-secret", http.StatusBadRequest},
		{"", "Bearer ops-secret", http.StatusOK},
	} {
		request := httptest.NewRequest(http.MethodGet, "/internal/payments/duplicate-refunds/dead"+testCase.query, nil)
		request.Header.Set("Authorization", testCase.authorization)
		recorder := httptest.NewRecorder()
		router.ServeHTTP(recorder, request)
		if recorder.Code != testCase.wantStatus {
			t.Fatalf("status = %d, want %d, body = %s", recorder.Code, testCase.wantStatus, recorder.Body.String())
		}
		if recorder.Code == http.StatusOK {
			var response httpx.PageResponse[deadDuplicateRefundResponse]
			if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
				t.Fatalf("decode dead refunds: %v", err)
			}
			if response.Total != 1 || len(response.Items) != 1 || response.Items[0] != deadDuplicateRefundResponse(refund) {
				t.Fatalf("dead refunds = %+v", response)
			}
			if recorder.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("cache-control = %q, want no-store", recorder.Header().Get("Cache-Control"))
			}
		}
	}
	if calls != 1 {
		t.Fatalf("list calls = %d, want 1", calls)
	}
}

func newOperationsTestRouter(service OperationsService, token string) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	operations := router.Group("/internal/payments")
	operations.Use(OpsAuthMiddleware(token))
	controller := NewOperationsController(service)
	operations.GET("/duplicate-refunds/dead", controller.ListDeadDuplicateRefunds)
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
