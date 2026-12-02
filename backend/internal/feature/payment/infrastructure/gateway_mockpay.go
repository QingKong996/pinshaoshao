package infrastructure

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"pinshaoshao/internal/feature/payment/application"
	"pinshaoshao/internal/feature/payment/domain"
	"pinshaoshao/internal/http/sessionclient"
)

const (
	loginPath                  = "/mockpay/api/v1/auth/login"
	createPaymentPath          = "/mockpay/api/v1/payments"
	paymentPathPrefix          = "/mockpay/api/v1/payments/"
	merchantOrderPaymentPrefix = "/mockpay/api/v1/payments/by-merchant-order/"
)

type mockPayClient struct {
	baseURL *url.URL
	session *sessionclient.Client
}

func NewMockPayClient(
	baseURL string,
	username string,
	password string,
	httpClient *http.Client,
) (*mockPayClient, error) {
	parsed, err := url.Parse(strings.TrimRight(strings.TrimSpace(baseURL), "/"))
	if err != nil ||
		(parsed.Scheme != "http" && parsed.Scheme != "https") ||
		parsed.Host == "" ||
		(parsed.Scheme == "http" && !isLoopbackHost(parsed.Hostname())) {
		return nil, fmt.Errorf("invalid mock payment gateway URL")
	}
	session, err := sessionclient.New(
		parsed.String(),
		loginPath,
		username,
		password,
		httpClient,
	)
	if err != nil {
		return nil, fmt.Errorf("create mock payment session: %w", err)
	}
	return &mockPayClient{baseURL: parsed, session: session}, nil
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func providerRequestError(err error) error {
	switch {
	case errors.Is(err, sessionclient.ErrLoginFailed):
		return fmt.Errorf("%w: authentication failed", domain.ErrPaymentProviderUnavailable)
	case errors.Is(err, context.DeadlineExceeded):
		return fmt.Errorf("%w: %w", domain.ErrPaymentProviderUnavailable, context.DeadlineExceeded)
	case errors.Is(err, context.Canceled):
		return fmt.Errorf("%w: %w", domain.ErrPaymentProviderUnavailable, context.Canceled)
	default:
		return fmt.Errorf("%w: request failed", domain.ErrPaymentProviderUnavailable)
	}
}

type createPaymentRequest struct {
	MerchantOrderNo  string     `json:"merchant_order_no"`
	AmountCents      int64      `json:"amount_cents"`
	Currency         string     `json:"currency"`
	Subject          string     `json:"subject"`
	NotifyURL        string     `json:"notify_url"`
	ReturnURL        string     `json:"return_url,omitempty"`
	ExpiresInSeconds int        `json:"expires_in_seconds,omitempty"`
	ExpiresAt        *time.Time `json:"expires_at,omitempty"`
}

type paymentResponse struct {
	PaymentNo       string     `json:"payment_no"`
	MerchantOrderNo string     `json:"merchant_order_no"`
	Status          string     `json:"status"`
	AmountCents     int64      `json:"amount_cents"`
	Currency        string     `json:"currency"`
	CheckoutURL     string     `json:"checkout_url"`
	ExpiresAt       time.Time  `json:"expires_at"`
	PaidAt          *time.Time `json:"paid_at"`
}

func (c *mockPayClient) CreatePayment(
	ctx context.Context,
	input application.ProviderPaymentRequest,
) (*application.ProviderPaymentResult, error) {
	var expiresAt *time.Time
	if !input.ExpiresAt.IsZero() {
		value := input.ExpiresAt.UTC()
		expiresAt = &value
	}
	payload, err := json.Marshal(createPaymentRequest{
		MerchantOrderNo:  input.MerchantOrderNo,
		AmountCents:      input.AmountCents,
		Currency:         input.Currency,
		Subject:          input.Subject,
		NotifyURL:        input.NotifyURL,
		ReturnURL:        input.ReturnURL,
		ExpiresInSeconds: int(input.ExpiresIn.Seconds()),
		ExpiresAt:        expiresAt,
	})
	if err != nil {
		return nil, fmt.Errorf("encode mock payment request: %w", err)
	}

	status, body, err := c.session.DoJSON(ctx, http.MethodPost, createPaymentPath, payload)
	if err != nil {
		return nil, paymentResponseError(status, err, "payment")
	}
	if status == http.StatusConflict {
		return nil, domain.ErrPaymentConflict
	}
	if status == http.StatusBadRequest {
		return nil, fmt.Errorf("%w: status %d", domain.ErrPaymentProviderInvalid, status)
	}
	if status != http.StatusOK && status != http.StatusCreated {
		return nil, fmt.Errorf("%w: status %d", domain.ErrPaymentProviderUnavailable, status)
	}

	payment, err := c.decodePayment(body)
	if err != nil {
		return nil, err
	}
	if payment.CheckoutURL == "" && payment.Status != "paid" && payment.Status != "closed" {
		return nil, domain.ErrPaymentProviderInvalid
	}
	return payment, nil
}

func (c *mockPayClient) decodePayment(body []byte) (*application.ProviderPaymentResult, error) {
	var result paymentResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("%w: decode payment response", domain.ErrPaymentProviderInvalid)
	}
	var checkoutURL string
	if strings.TrimSpace(result.CheckoutURL) != "" {
		checkoutURL, _ = c.resolveCheckoutURL(result.CheckoutURL)
	}
	payment := &application.ProviderPaymentResult{
		PaymentNo:   result.PaymentNo,
		MerchantNo:  result.MerchantOrderNo,
		Status:      result.Status,
		AmountCents: result.AmountCents,
		Currency:    result.Currency,
		CheckoutURL: checkoutURL,
		ExpiresAt:   result.ExpiresAt,
	}
	if result.PaidAt != nil {
		payment.PaidAt = result.PaidAt.UTC()
	}
	return payment, nil
}

func (c *mockPayClient) GetPayment(
	ctx context.Context,
	providerPaymentNo string,
) (*application.ProviderPaymentResult, error) {
	providerPaymentNo = strings.TrimSpace(providerPaymentNo)
	if providerPaymentNo == "" {
		return nil, domain.ErrPaymentProviderInvalid
	}

	return c.getPayment(ctx, paymentPathPrefix+url.PathEscape(providerPaymentNo))
}

func (c *mockPayClient) GetPaymentByMerchantNo(
	ctx context.Context,
	merchantOrderNo string,
) (*application.ProviderPaymentResult, error) {
	merchantOrderNo = strings.TrimSpace(merchantOrderNo)
	if merchantOrderNo == "" {
		return nil, domain.ErrPaymentProviderInvalid
	}

	return c.getPayment(ctx, merchantOrderPaymentPrefix+url.PathEscape(merchantOrderNo))
}

func (c *mockPayClient) getPayment(
	ctx context.Context,
	path string,
) (*application.ProviderPaymentResult, error) {
	status, body, err := c.session.DoJSON(ctx, http.MethodGet, path, nil)
	if err != nil {
		return nil, paymentResponseError(status, err, "payment")
	}

	switch status {
	case http.StatusOK:
		return c.decodePayment(body)
	case http.StatusNotFound:
		return nil, fmt.Errorf("%w: status %d", domain.ErrPaymentProviderNotFound, status)
	case http.StatusBadRequest:
		return nil, fmt.Errorf("%w: status %d", domain.ErrPaymentProviderInvalid, status)
	default:
		return nil, fmt.Errorf("%w: status %d", domain.ErrPaymentProviderUnavailable, status)
	}
}

func (c *mockPayClient) ClosePayment(ctx context.Context, providerPaymentNo string) error {
	providerPaymentNo = strings.TrimSpace(providerPaymentNo)
	if providerPaymentNo == "" {
		return domain.ErrPaymentProviderInvalid
	}

	path := paymentPathPrefix + url.PathEscape(providerPaymentNo) + "/close"
	status, _, err := c.session.DoJSON(ctx, http.MethodPost, path, nil)
	if err != nil {
		return paymentResponseError(status, err, "payment")
	}

	if status == http.StatusOK {
		return nil
	}
	return paymentStatusError(status)
}

func paymentStatusError(status int) error {
	switch status {
	case http.StatusConflict:
		return fmt.Errorf("%w: status %d", domain.ErrPaymentConflict, status)
	case http.StatusNotFound:
		return fmt.Errorf("%w: status %d", domain.ErrPaymentProviderNotFound, status)
	case http.StatusBadRequest:
		return fmt.Errorf("%w: status %d", domain.ErrPaymentProviderInvalid, status)
	default:
		return fmt.Errorf("%w: status %d", domain.ErrPaymentProviderUnavailable, status)
	}
}

func paymentResponseError(status int, err error, responseType string) error {
	err = providerRequestError(err)
	if status != 0 {
		return fmt.Errorf("read %s response: %w", responseType, err)
	}
	return err
}

type refundPaymentRequest struct {
	RefundNo    string `json:"refund_no"`
	AmountCents int64  `json:"amount_cents"`
	Reason      string `json:"reason"`
}

type refundPaymentResponse struct {
	RefundNo         string    `json:"refund_no"`
	ProviderRefundNo string    `json:"provider_refund_no"`
	PaymentNo        string    `json:"payment_no"`
	AmountCents      int64     `json:"amount_cents"`
	Status           string    `json:"status"`
	RefundedAt       time.Time `json:"refunded_at"`
}

func (c *mockPayClient) RefundPayment(
	ctx context.Context,
	providerPaymentNo string,
	input application.ProviderRefundRequest,
) (*application.ProviderRefundResult, error) {
	providerPaymentNo = strings.TrimSpace(providerPaymentNo)
	if providerPaymentNo == "" ||
		strings.TrimSpace(input.RefundNo) == "" ||
		input.AmountCents <= 0 ||
		strings.TrimSpace(input.Reason) == "" {
		return nil, domain.ErrPaymentProviderInvalid
	}
	payload, err := json.Marshal(refundPaymentRequest{
		RefundNo:    input.RefundNo,
		AmountCents: input.AmountCents,
		Reason:      input.Reason,
	})
	if err != nil {
		return nil, fmt.Errorf("encode mock refund request: %w", err)
	}

	path := paymentPathPrefix + url.PathEscape(providerPaymentNo) + "/refunds"
	status, body, err := c.session.DoJSON(ctx, http.MethodPost, path, payload)
	if err != nil {
		return nil, paymentResponseError(status, err, "refund")
	}

	if status != http.StatusOK && status != http.StatusCreated {
		return nil, paymentStatusError(status)
	}

	var result refundPaymentResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("%w: decode refund response", domain.ErrPaymentProviderInvalid)
	}
	if result.RefundNo != input.RefundNo ||
		result.PaymentNo != providerPaymentNo ||
		result.AmountCents != input.AmountCents ||
		result.Status != "succeeded" ||
		strings.TrimSpace(result.ProviderRefundNo) == "" ||
		result.RefundedAt.IsZero() {
		return nil, domain.ErrPaymentProviderInvalid
	}
	return &application.ProviderRefundResult{
		RefundNo:         result.RefundNo,
		ProviderRefundNo: result.ProviderRefundNo,
		Status:           result.Status,
		AmountCents:      result.AmountCents,
		RefundedAt:       result.RefundedAt.UTC(),
	}, nil
}

func (c *mockPayClient) resolveCheckoutURL(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", errors.New("empty checkout URL")
	}
	parsed, err := url.Parse(value)
	if err != nil {
		return "", err
	}
	if !parsed.IsAbs() {
		parsed = c.baseURL.ResolveReference(parsed)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", errors.New("unsupported checkout URL scheme")
	}
	if parsed.Host == "" || parsed.User != nil {
		return "", errors.New("invalid checkout URL")
	}
	return parsed.String(), nil
}
