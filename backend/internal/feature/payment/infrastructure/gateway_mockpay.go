package infrastructure

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"pinshaoshao/internal/feature/payment/application"
	"strings"
	"time"

	"pinshaoshao/internal/feature/payment/domain"

	"pinshaoshao/internal/http/sessionclient"
)

const (
	loginPath                  = "/mockpay/api/v1/auth/login"
	createPaymentPath          = "/mockpay/api/v1/payments"
	paymentPathPrefix          = "/mockpay/api/v1/payments/"
	merchantOrderPaymentPrefix = "/mockpay/api/v1/payments/by-merchant-order/"
	maxResponseBytes           = 64 << 10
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

	endpoint := c.baseURL.ResolveReference(&url.URL{Path: createPaymentPath})
	response, err := c.session.Do(ctx, func() (*http.Request, error) {
		request, err := http.NewRequest(
			http.MethodPost,
			endpoint.String(),
			bytes.NewReader(payload),
		)
		if err != nil {
			return nil, fmt.Errorf("create mock payment request: %w", err)
		}
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Accept", "application/json")
		return request, nil
	})
	if err != nil {
		return nil, providerRequestError(err)
	}
	defer response.Body.Close()

	body, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes))
	if err != nil {
		return nil, fmt.Errorf("read payment response: %w", providerRequestError(err))
	}
	if response.StatusCode == http.StatusConflict {
		return nil, domain.ErrPaymentConflict
	}
	if response.StatusCode == http.StatusBadRequest {
		return nil, fmt.Errorf("%w: status %d", domain.ErrPaymentProviderInvalid, response.StatusCode)
	}
	if response.StatusCode != http.StatusOK && response.StatusCode != http.StatusCreated {
		return nil, fmt.Errorf("%w: status %d", domain.ErrPaymentProviderUnavailable, response.StatusCode)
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

	endpoint := c.baseURL.ResolveReference(&url.URL{
		Path: paymentPathPrefix + url.PathEscape(providerPaymentNo),
	})
	return c.getPayment(ctx, endpoint)
}

func (c *mockPayClient) GetPaymentByMerchantNo(
	ctx context.Context,
	merchantOrderNo string,
) (*application.ProviderPaymentResult, error) {
	merchantOrderNo = strings.TrimSpace(merchantOrderNo)
	if merchantOrderNo == "" {
		return nil, domain.ErrPaymentProviderInvalid
	}

	endpoint := c.baseURL.ResolveReference(&url.URL{
		Path: merchantOrderPaymentPrefix + url.PathEscape(merchantOrderNo),
	})
	return c.getPayment(ctx, endpoint)
}

func (c *mockPayClient) getPayment(
	ctx context.Context,
	endpoint *url.URL,
) (*application.ProviderPaymentResult, error) {
	response, err := c.session.Do(ctx, func() (*http.Request, error) {
		request, err := http.NewRequest(http.MethodGet, endpoint.String(), nil)
		if err != nil {
			return nil, fmt.Errorf("create mock payment query request: %w", err)
		}
		request.Header.Set("Accept", "application/json")
		return request, nil
	})
	if err != nil {
		return nil, providerRequestError(err)
	}
	defer response.Body.Close()

	body, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes))
	if err != nil {
		return nil, fmt.Errorf("read payment response: %w", providerRequestError(err))
	}
	switch response.StatusCode {
	case http.StatusOK:
		return c.decodePayment(body)
	case http.StatusNotFound:
		return nil, fmt.Errorf("%w: status %d", domain.ErrPaymentProviderNotFound, response.StatusCode)
	case http.StatusBadRequest:
		return nil, fmt.Errorf("%w: status %d", domain.ErrPaymentProviderInvalid, response.StatusCode)
	default:
		return nil, fmt.Errorf("%w: status %d", domain.ErrPaymentProviderUnavailable, response.StatusCode)
	}
}

func (c *mockPayClient) ClosePayment(ctx context.Context, providerPaymentNo string) error {
	providerPaymentNo = strings.TrimSpace(providerPaymentNo)
	if providerPaymentNo == "" {
		return domain.ErrPaymentProviderInvalid
	}

	endpoint := c.baseURL.ResolveReference(&url.URL{
		Path: paymentPathPrefix + url.PathEscape(providerPaymentNo) + "/close",
	})
	response, err := c.session.Do(ctx, func() (*http.Request, error) {
		request, err := http.NewRequest(http.MethodPost, endpoint.String(), nil)
		if err != nil {
			return nil, fmt.Errorf("create mock payment close request: %w", err)
		}
		request.Header.Set("Accept", "application/json")
		return request, nil
	})
	if err != nil {
		return providerRequestError(err)
	}
	defer response.Body.Close()

	if _, err := io.Copy(io.Discard, io.LimitReader(response.Body, maxResponseBytes)); err != nil {
		return fmt.Errorf("read payment response: %w", providerRequestError(err))
	}
	switch response.StatusCode {
	case http.StatusOK:
		return nil
	case http.StatusConflict:
		return fmt.Errorf("%w: status %d", domain.ErrPaymentConflict, response.StatusCode)
	case http.StatusNotFound:
		return fmt.Errorf("%w: status %d", domain.ErrPaymentProviderNotFound, response.StatusCode)
	case http.StatusBadRequest:
		return fmt.Errorf("%w: status %d", domain.ErrPaymentProviderInvalid, response.StatusCode)
	default:
		return fmt.Errorf("%w: status %d", domain.ErrPaymentProviderUnavailable, response.StatusCode)
	}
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

	endpoint := c.baseURL.ResolveReference(&url.URL{
		Path: paymentPathPrefix + url.PathEscape(providerPaymentNo) + "/refunds",
	})
	response, err := c.session.Do(ctx, func() (*http.Request, error) {
		request, err := http.NewRequest(
			http.MethodPost,
			endpoint.String(),
			bytes.NewReader(payload),
		)
		if err != nil {
			return nil, fmt.Errorf("create mock refund request: %w", err)
		}
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Accept", "application/json")
		return request, nil
	})
	if err != nil {
		return nil, providerRequestError(err)
	}
	defer response.Body.Close()

	body, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes))
	if err != nil {
		return nil, fmt.Errorf("read refund response: %w", providerRequestError(err))
	}
	switch response.StatusCode {
	case http.StatusOK, http.StatusCreated:
	case http.StatusConflict:
		return nil, fmt.Errorf("%w: status %d", domain.ErrPaymentConflict, response.StatusCode)
	case http.StatusNotFound:
		return nil, fmt.Errorf("%w: status %d", domain.ErrPaymentProviderNotFound, response.StatusCode)
	case http.StatusBadRequest:
		return nil, fmt.Errorf("%w: status %d", domain.ErrPaymentProviderInvalid, response.StatusCode)
	default:
		return nil, fmt.Errorf("%w: status %d", domain.ErrPaymentProviderUnavailable, response.StatusCode)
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
