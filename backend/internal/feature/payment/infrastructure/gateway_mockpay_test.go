package infrastructure

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"pinshaoshao/internal/feature/payment/application"
	"strings"
	"testing"
	"time"

	"pinshaoshao/internal/feature/payment/domain"
)

const (
	testUsername = "mockpay-test"
	testPassword = "mockpay-test-password"
	testToken    = "mockpay-session-token"
)

func TestNewClientRejectsCleartextRemoteGateway(t *testing.T) {
	if _, err := NewMockPayClient("http://payments.example.com", testUsername, testPassword, nil); err == nil {
		t.Fatal("cleartext remote gateway must be rejected")
	}
	if _, err := NewMockPayClient("https://payments.example.com", testUsername, testPassword, nil); err != nil {
		t.Fatalf("HTTPS gateway: %v", err)
	}
}

type paymentRoundTripperFunc func(*http.Request) (*http.Response, error)

func (transport paymentRoundTripperFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return transport(request)
}

func TestClientGetPaymentOmitsSensitiveProviderFailureDetails(t *testing.T) {
	const providerNo = "8ad23f19-24f5-48b8-bbc7-243e1f1e0a98"
	for _, testCase := range []struct {
		name string
		fail paymentRoundTripperFunc
	}{
		{
			name: "transport error",
			fail: func(request *http.Request) (*http.Response, error) {
				return nil, errors.New("could not reach " + request.URL.String())
			},
		},
		{
			name: "error response body",
			fail: func(request *http.Request) (*http.Response, error) {
				return &http.Response{
					StatusCode: http.StatusBadGateway,
					Body:       io.NopCloser(strings.NewReader(request.URL.String())),
				}, nil
			},
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			client, err := NewMockPayClient("http://localhost:8080", testUsername, testPassword, &http.Client{
				Transport: paymentRoundTripperFunc(func(request *http.Request) (*http.Response, error) {
					if request.URL.Path == loginPath {
						body, err := json.Marshal(map[string]string{"token": testToken})
						if err != nil {
							return nil, err
						}
						return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(string(body)))}, nil
					}
					return testCase.fail(request)
				}),
			})
			if err != nil {
				t.Fatalf("create client: %v", err)
			}
			_, err = client.GetPayment(context.Background(), providerNo)
			if !errors.Is(err, domain.ErrPaymentProviderUnavailable) || strings.Contains(err.Error(), providerNo) {
				t.Fatalf("expected a redacted provider failure, got %v", err)
			}
		})
	}
}

func TestClientCreatePayment(t *testing.T) {
	const merchantNo = "4f2614df-f674-4b5e-a9e4-3fc5e7f62013"
	const providerNo = "8ad23f19-24f5-48b8-bbc7-243e1f1e0a98"
	expiresAt := time.Now().Add(20 * time.Minute).UTC()

	var received createPaymentRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == loginPath {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]string{"token": testToken})
			return
		}
		if r.Method != http.MethodPost || r.URL.Path != createPaymentPath {
			t.Fatalf("request = %s %s", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer "+testToken {
			t.Fatalf("authorization = %q", got)
		}
		if err := json.NewDecoder(r.Body).Decode(&received); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"payment_no":        providerNo,
			"merchant_order_no": merchantNo,
			"status":            "pending",
			"amount_cents":      3998,
			"currency":          "CNY",
			"checkout_url":      "/mockpay/checkout/" + providerNo,
			"expires_at":        time.Now().Add(30 * time.Minute),
		})
	}))
	defer server.Close()

	client, err := NewMockPayClient(server.URL, testUsername, testPassword, nil)
	if err != nil {
		t.Fatalf("new client: %v", err)
	}
	result, err := client.CreatePayment(context.Background(), application.ProviderPaymentRequest{
		MerchantOrderNo: merchantNo,
		AmountCents:     3998,
		Currency:        domain.CurrencyCNY,
		Subject:         "Order #7",
		NotifyURL:       "http://localhost:8080/api/v1/payment/webhook",
		ReturnURL:       "http://localhost:5173/orders/7",
		ExpiresIn:       20 * time.Minute,
		ExpiresAt:       expiresAt,
	})
	if err != nil {
		t.Fatalf("create payment: %v", err)
	}
	if received.MerchantOrderNo != merchantNo ||
		received.AmountCents != 3998 ||
		received.NotifyURL != "http://localhost:8080/api/v1/payment/webhook" ||
		received.ExpiresInSeconds != 1200 ||
		received.ExpiresAt == nil ||
		!received.ExpiresAt.Equal(expiresAt) {
		t.Fatalf("request = %+v", received)
	}
	if result.PaymentNo != providerNo ||
		result.MerchantNo != merchantNo ||
		result.CheckoutURL != server.URL+"/mockpay/checkout/"+providerNo {
		t.Fatalf("result = %+v", result)
	}
}

func TestClientCreatePaymentDecodesPaidAtWithoutCheckoutURL(t *testing.T) {
	const merchantNo = "4f2614df-f674-4b5e-a9e4-3fc5e7f62013"
	const providerNo = "8ad23f19-24f5-48b8-bbc7-243e1f1e0a98"
	paidAt := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == loginPath {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]string{"token": testToken})
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"payment_no":        providerNo,
			"merchant_order_no": merchantNo,
			"status":            "paid",
			"amount_cents":      3998,
			"currency":          "CNY",
			"paid_at":           paidAt,
			"expires_at":        paidAt.Add(30 * time.Minute),
		})
	}))
	defer server.Close()

	client, err := NewMockPayClient(server.URL, testUsername, testPassword, nil)
	if err != nil {
		t.Fatalf("new client: %v", err)
	}
	result, err := client.CreatePayment(context.Background(), application.ProviderPaymentRequest{
		MerchantOrderNo: merchantNo,
		AmountCents:     3998,
		Currency:        domain.CurrencyCNY,
		Subject:         "Order #7",
		NotifyURL:       "http://localhost:8080/api/v1/payment/webhook",
		ExpiresIn:       20 * time.Minute,
	})
	if err != nil {
		t.Fatalf("create payment: %v", err)
	}
	if result.Status != "paid" || !result.PaidAt.Equal(paidAt) || result.CheckoutURL != "" {
		t.Fatalf("result = %+v, want paid with paid_at %s", result, paidAt)
	}
}

func TestClientGetPayment(t *testing.T) {
	const (
		merchantNo = "4f2614df-f674-4b5e-a9e4-3fc5e7f62013"
		providerNo = "8ad23f19-24f5-48b8-bbc7-243e1f1e0a98"
	)
	paidAt := time.Date(2026, 11, 28, 10, 30, 0, 0, time.UTC)
	tests := []struct {
		name     string
		status   string
		paidAt   *time.Time
		wantPaid bool
	}{
		{name: "paid", status: "paid", paidAt: &paidAt, wantPaid: true},
		{name: "closed", status: "closed"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == loginPath {
					w.Header().Set("Content-Type", "application/json")
					_ = json.NewEncoder(w).Encode(map[string]string{"token": testToken})
					return
				}
				if r.Method != http.MethodGet ||
					r.URL.Path != paymentPathPrefix+providerNo {
					t.Fatalf("request = %s %s", r.Method, r.URL.Path)
				}
				if got := r.Header.Get("Authorization"); got != "Bearer "+testToken {
					t.Fatalf("authorization = %q", got)
				}
				w.Header().Set("Content-Type", "application/json")
				_ = json.NewEncoder(w).Encode(map[string]any{
					"payment_no":        providerNo,
					"merchant_order_no": merchantNo,
					"status":            tt.status,
					"amount_cents":      3998,
					"currency":          "CNY",
					"paid_at":           tt.paidAt,
				})
			}))
			defer server.Close()

			client, err := NewMockPayClient(server.URL, testUsername, testPassword, nil)
			if err != nil {
				t.Fatalf("new client: %v", err)
			}
			result, err := client.GetPayment(context.Background(), providerNo)
			if err != nil {
				t.Fatalf("get payment: %v", err)
			}
			if result.PaymentNo != providerNo ||
				result.MerchantNo != merchantNo ||
				result.Status != tt.status ||
				result.AmountCents != 3998 ||
				result.Currency != domain.CurrencyCNY {
				t.Fatalf("result = %+v", result)
			}
			if tt.wantPaid && !result.PaidAt.Equal(paidAt) {
				t.Fatalf("paid_at = %s, want %s", result.PaidAt, paidAt)
			}
			if !tt.wantPaid && !result.PaidAt.IsZero() {
				t.Fatalf("paid_at = %s, want zero", result.PaidAt)
			}
		})
	}
}

func TestClientGetPaymentByMerchantNoAndNotFound(t *testing.T) {
	const merchantNo = "4f2614df-f674-4b5e-a9e4-3fc5e7f62013"
	const providerNo = "8ad23f19-24f5-48b8-bbc7-243e1f1e0a98"

	found := true
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == loginPath {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]string{"token": testToken})
			return
		}
		if r.Method != http.MethodGet || r.URL.Path != merchantOrderPaymentPrefix+merchantNo {
			t.Fatalf("request = %s %s", r.Method, r.URL.Path)
		}
		if !found {
			http.Error(w, "payment not found", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"payment_no":        providerNo,
			"merchant_order_no": merchantNo,
			"status":            "pending",
			"amount_cents":      3998,
			"currency":          "CNY",
		})
	}))
	defer server.Close()

	client, err := NewMockPayClient(server.URL, testUsername, testPassword, nil)
	if err != nil {
		t.Fatalf("new client: %v", err)
	}
	result, err := client.GetPaymentByMerchantNo(context.Background(), merchantNo)
	if err != nil {
		t.Fatalf("get payment by merchant no: %v", err)
	}
	if result.PaymentNo != providerNo || result.MerchantNo != merchantNo {
		t.Fatalf("result = %+v", result)
	}

	found = false
	_, err = client.GetPaymentByMerchantNo(context.Background(), merchantNo)
	if !errors.Is(err, domain.ErrPaymentProviderNotFound) {
		t.Fatalf("error = %v, want %v", err, domain.ErrPaymentProviderNotFound)
	}
}

func TestClientClosePayment(t *testing.T) {
	const providerNo = "8ad23f19-24f5-48b8-bbc7-243e1f1e0a98"

	var calls int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == loginPath {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]string{"token": testToken})
			return
		}
		calls++
		if r.Method != http.MethodPost ||
			r.URL.Path != paymentPathPrefix+providerNo+"/close" {
			t.Fatalf("request = %s %s", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer "+testToken {
			t.Fatalf("authorization = %q", got)
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client, err := NewMockPayClient(server.URL, testUsername, testPassword, nil)
	if err != nil {
		t.Fatalf("new client: %v", err)
	}
	if err := client.ClosePayment(context.Background(), providerNo); err != nil {
		t.Fatalf("close payment: %v", err)
	}
	if calls != 1 {
		t.Fatalf("calls = %d, want 1", calls)
	}
}

func TestClientClosePaymentMapsConflictNotFoundAndBadRequest(t *testing.T) {
	statusCode := http.StatusConflict
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == loginPath {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]string{"token": testToken})
			return
		}
		http.Error(w, "error", statusCode)
	}))
	defer server.Close()

	client, err := NewMockPayClient(server.URL, testUsername, testPassword, nil)
	if err != nil {
		t.Fatalf("new client: %v", err)
	}

	err = client.ClosePayment(context.Background(), "8ad23f19-24f5-48b8-bbc7-243e1f1e0a98")
	if !errors.Is(err, domain.ErrPaymentConflict) {
		t.Fatalf("409 error = %v, want %v", err, domain.ErrPaymentConflict)
	}

	statusCode = http.StatusNotFound
	err = client.ClosePayment(context.Background(), "8ad23f19-24f5-48b8-bbc7-243e1f1e0a98")
	if !errors.Is(err, domain.ErrPaymentProviderNotFound) {
		t.Fatalf("404 error = %v, want %v", err, domain.ErrPaymentProviderNotFound)
	}

	statusCode = http.StatusBadRequest
	err = client.ClosePayment(context.Background(), "8ad23f19-24f5-48b8-bbc7-243e1f1e0a98")
	if !errors.Is(err, domain.ErrPaymentProviderInvalid) {
		t.Fatalf("400 error = %v, want %v", err, domain.ErrPaymentProviderInvalid)
	}
}

func TestClientRefundPayment(t *testing.T) {
	const (
		providerNo       = "8ad23f19-24f5-48b8-bbc7-243e1f1e0a98"
		refundNo         = "dfa6b2df-e55d-47fa-97f9-0fe58e02e99e"
		providerRefundNo = "68ccf395-3fd5-4056-aa35-0b0e2eb9e22b"
	)
	refundedAt := time.Date(2026, 11, 26, 10, 0, 0, 0, time.UTC)

	var received refundPaymentRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == loginPath {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]string{"token": testToken})
			return
		}
		if r.Method != http.MethodPost ||
			r.URL.Path != paymentPathPrefix+providerNo+"/refunds" {
			t.Fatalf("request = %s %s", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer "+testToken {
			t.Fatalf("authorization = %q", got)
		}
		if err := json.NewDecoder(r.Body).Decode(&received); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"refund_no":          refundNo,
			"provider_refund_no": providerRefundNo,
			"payment_no":         providerNo,
			"amount_cents":       3998,
			"status":             "succeeded",
			"refunded_at":        refundedAt,
		})
	}))
	defer server.Close()

	client, err := NewMockPayClient(server.URL, testUsername, testPassword, nil)
	if err != nil {
		t.Fatalf("new client: %v", err)
	}
	result, err := client.RefundPayment(
		context.Background(),
		providerNo,
		application.ProviderRefundRequest{
			RefundNo:    refundNo,
			AmountCents: 3998,
			Reason:      "order_cancelled_after_payment",
		},
	)
	if err != nil {
		t.Fatalf("refund payment: %v", err)
	}
	if received.RefundNo != refundNo ||
		received.AmountCents != 3998 ||
		result.ProviderRefundNo != providerRefundNo ||
		result.Status != "succeeded" ||
		!result.RefundedAt.Equal(refundedAt) {
		t.Fatalf("request/result = %+v/%+v", received, result)
	}
}

func TestClientRefundPaymentMapsConflictAndNotFound(t *testing.T) {
	const providerNo = "8ad23f19-24f5-48b8-bbc7-243e1f1e0a98"
	statusCode := http.StatusConflict
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == loginPath {
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]string{"token": testToken})
			return
		}
		http.Error(w, "refund error", statusCode)
	}))
	defer server.Close()

	client, err := NewMockPayClient(server.URL, testUsername, testPassword, nil)
	if err != nil {
		t.Fatalf("new client: %v", err)
	}
	req := application.ProviderRefundRequest{
		RefundNo:    "dfa6b2df-e55d-47fa-97f9-0fe58e02e99e",
		AmountCents: 3998,
		Reason:      "order_cancelled_after_payment",
	}

	_, err = client.RefundPayment(context.Background(), providerNo, req)
	if !errors.Is(err, domain.ErrPaymentConflict) {
		t.Fatalf("409 error = %v, want %v", err, domain.ErrPaymentConflict)
	}

	statusCode = http.StatusNotFound
	_, err = client.RefundPayment(context.Background(), providerNo, req)
	if !errors.Is(err, domain.ErrPaymentProviderNotFound) {
		t.Fatalf("404 error = %v, want %v", err, domain.ErrPaymentProviderNotFound)
	}
}
