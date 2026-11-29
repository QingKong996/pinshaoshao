package mockpay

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
	"strings"
	"time"

	"pinshaoshao/internal/feature/payment/apperr"
	"pinshaoshao/internal/feature/payment/model"
	"pinshaoshao/internal/http/sessionclient"
)

const (
	loginPath                  = "/mockpay/api/v1/auth/login"
	createPaymentPath          = "/mockpay/api/v1/payments"
	paymentPathPrefix          = "/mockpay/api/v1/payments/"
	merchantOrderPaymentPrefix = "/mockpay/api/v1/payments/by-merchant-order/"
	maxResponseBytes           = 64 << 10
	maxErrorBodyBytes          = 512
)

type Client struct {
	baseURL *url.URL
	session *sessionclient.Client
}

func NewClient(
	baseURL string,
	username string,
	password string,
	httpClient *http.Client,
) (*Client, error) {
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
	return &Client{baseURL: parsed, session: session}, nil
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func providerErrorBody(body []byte) string {
	value := strings.Join(strings.Fields(string(body)), " ")
	if len(value) <= maxErrorBodyBytes {
		return value
	}
	return strings.ToValidUTF8(value[:maxErrorBodyBytes], "") + "..."
}

type createPaymentRequest struct {
	MerchantOrderNo  string `json:"merchant_order_no"`
	AmountCents      int64  `json:"amount_cents"`
	Currency         string `json:"currency"`
	Subject          string `json:"subject"`
	NotifyURL        string `json:"notify_url"`
	ReturnURL        string `json:"return_url,omitempty"`
	ExpiresInSeconds int    `json:"expires_in_seconds,omitempty"`
}

type createPaymentResponse struct {
	PaymentNo       string     `json:"payment_no"`
	MerchantOrderNo string     `json:"merchant_order_no"`
	Status          string     `json:"status"`
	AmountCents     int64      `json:"amount_cents"`
	Currency        string     `json:"currency"`
	CheckoutURL     string     `json:"checkout_url"`
	ExpiresAt       time.Time  `json:"expires_at"`
	PaidAt          *time.Time `json:"paid_at"`
}

type getPaymentResponse struct {
	PaymentNo       string     `json:"payment_no"`
	MerchantOrderNo string     `json:"merchant_order_no"`
	Status          string     `json:"status"`
	AmountCents     int64      `json:"amount_cents"`
	Currency        string     `json:"currency"`
	PaidAt          *time.Time `json:"paid_at"`
}

func (c *Client) CreatePayment(
	ctx context.Context,
	input model.ProviderPaymentRequest,
) (*model.ProviderPaymentResult, error) {
	payload, err := json.Marshal(createPaymentRequest{
		MerchantOrderNo:  input.MerchantOrderNo,
		AmountCents:      input.AmountCents,
		Currency:         input.Currency,
		Subject:          input.Subject,
		NotifyURL:        input.NotifyURL,
		ReturnURL:        input.ReturnURL,
		ExpiresInSeconds: int(input.ExpiresIn.Seconds()),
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
		return nil, fmt.Errorf("%w: %v", apperr.ErrPaymentProviderUnavailable, err)
	}
	defer response.Body.Close()

	body, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes))
	if err != nil {
		return nil, fmt.Errorf("%w: read response: %v", apperr.ErrPaymentProviderUnavailable, err)
	}
	if response.StatusCode == http.StatusConflict {
		return nil, apperr.ErrPaymentConflict
	}
	if response.StatusCode == http.StatusBadRequest {
		return nil, fmt.Errorf(
			"%w: status %d: %s",
			apperr.ErrPaymentProviderInvalid,
			response.StatusCode,
			providerErrorBody(body),
		)
	}
	if response.StatusCode != http.StatusOK && response.StatusCode != http.StatusCreated {
		return nil, fmt.Errorf(
			"%w: status %d: %s",
			apperr.ErrPaymentProviderUnavailable,
			response.StatusCode,
			providerErrorBody(body),
		)
	}

	var result createPaymentResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("%w: decode response: %v", apperr.ErrPaymentProviderInvalid, err)
	}
	var checkoutURL string
	if strings.TrimSpace(result.CheckoutURL) != "" {
		resolved, err := c.resolveCheckoutURL(result.CheckoutURL)
		if err != nil {
			return nil, apperr.ErrPaymentProviderInvalid
		}
		checkoutURL = resolved
	} else if result.Status != "paid" && result.Status != "closed" {
		return nil, apperr.ErrPaymentProviderInvalid
	}
	payment := &model.ProviderPaymentResult{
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

func (c *Client) GetPayment(
	ctx context.Context,
	providerPaymentNo string,
) (*model.ProviderPaymentResult, error) {
	providerPaymentNo = strings.TrimSpace(providerPaymentNo)
	if providerPaymentNo == "" {
		return nil, apperr.ErrPaymentProviderInvalid
	}

	endpoint := c.baseURL.ResolveReference(&url.URL{
		Path: paymentPathPrefix + url.PathEscape(providerPaymentNo),
	})
	return c.getPayment(ctx, endpoint)
}

func (c *Client) GetPaymentByMerchantNo(
	ctx context.Context,
	merchantOrderNo string,
) (*model.ProviderPaymentResult, error) {
	merchantOrderNo = strings.TrimSpace(merchantOrderNo)
	if merchantOrderNo == "" {
		return nil, apperr.ErrPaymentProviderInvalid
	}

	endpoint := c.baseURL.ResolveReference(&url.URL{
		Path: merchantOrderPaymentPrefix + url.PathEscape(merchantOrderNo),
	})
	return c.getPayment(ctx, endpoint)
}

func (c *Client) getPayment(
	ctx context.Context,
	endpoint *url.URL,
) (*model.ProviderPaymentResult, error) {
	response, err := c.session.Do(ctx, func() (*http.Request, error) {
		request, err := http.NewRequest(http.MethodGet, endpoint.String(), nil)
		if err != nil {
			return nil, fmt.Errorf("create mock payment query request: %w", err)
		}
		request.Header.Set("Accept", "application/json")
		return request, nil
	})
	if err != nil {
		return nil, fmt.Errorf("%w: %v", apperr.ErrPaymentProviderUnavailable, err)
	}
	defer response.Body.Close()

	body, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes))
	if err != nil {
		return nil, fmt.Errorf("%w: read response: %v", apperr.ErrPaymentProviderUnavailable, err)
	}
	switch response.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound:
		return nil, fmt.Errorf(
			"%w: status %d: %s",
			apperr.ErrPaymentProviderNotFound,
			response.StatusCode,
			providerErrorBody(body),
		)
	case http.StatusBadRequest:
		return nil, fmt.Errorf(
			"%w: status %d: %s",
			apperr.ErrPaymentProviderInvalid,
			response.StatusCode,
			providerErrorBody(body),
		)
	default:
		return nil, fmt.Errorf(
			"%w: status %d: %s",
			apperr.ErrPaymentProviderUnavailable,
			response.StatusCode,
			providerErrorBody(body),
		)
	}

	var result getPaymentResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("%w: decode response: %v", apperr.ErrPaymentProviderInvalid, err)
	}
	payment := &model.ProviderPaymentResult{
		PaymentNo:   result.PaymentNo,
		MerchantNo:  result.MerchantOrderNo,
		Status:      result.Status,
		AmountCents: result.AmountCents,
		Currency:    result.Currency,
	}
	if result.PaidAt != nil {
		payment.PaidAt = result.PaidAt.UTC()
	}
	return payment, nil
}

func (c *Client) ClosePayment(ctx context.Context, providerPaymentNo string) error {
	providerPaymentNo = strings.TrimSpace(providerPaymentNo)
	if providerPaymentNo == "" {
		return apperr.ErrPaymentProviderInvalid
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
		return fmt.Errorf("%w: %v", apperr.ErrPaymentProviderUnavailable, err)
	}
	defer response.Body.Close()

	body, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes))
	if err != nil {
		return fmt.Errorf("%w: read response: %v", apperr.ErrPaymentProviderUnavailable, err)
	}
	switch response.StatusCode {
	case http.StatusOK:
		return nil
	case http.StatusConflict:
		return fmt.Errorf(
			"%w: status %d: %s",
			apperr.ErrPaymentConflict,
			response.StatusCode,
			providerErrorBody(body),
		)
	case http.StatusNotFound:
		return fmt.Errorf(
			"%w: status %d: %s",
			apperr.ErrPaymentProviderNotFound,
			response.StatusCode,
			providerErrorBody(body),
		)
	case http.StatusBadRequest:
		return fmt.Errorf(
			"%w: status %d: %s",
			apperr.ErrPaymentProviderInvalid,
			response.StatusCode,
			providerErrorBody(body),
		)
	default:
		return fmt.Errorf(
			"%w: status %d: %s",
			apperr.ErrPaymentProviderUnavailable,
			response.StatusCode,
			providerErrorBody(body),
		)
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

func (c *Client) RefundPayment(
	ctx context.Context,
	providerPaymentNo string,
	input model.ProviderRefundRequest,
) (*model.ProviderRefundResult, error) {
	providerPaymentNo = strings.TrimSpace(providerPaymentNo)
	if providerPaymentNo == "" ||
		strings.TrimSpace(input.RefundNo) == "" ||
		input.AmountCents <= 0 ||
		strings.TrimSpace(input.Reason) == "" {
		return nil, apperr.ErrPaymentProviderInvalid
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
		return nil, fmt.Errorf("%w: %v", apperr.ErrPaymentProviderUnavailable, err)
	}
	defer response.Body.Close()

	body, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes))
	if err != nil {
		return nil, fmt.Errorf("%w: read response: %v", apperr.ErrPaymentProviderUnavailable, err)
	}
	switch response.StatusCode {
	case http.StatusOK, http.StatusCreated:
	case http.StatusConflict:
		return nil, fmt.Errorf(
			"%w: status %d: %s",
			apperr.ErrPaymentConflict,
			response.StatusCode,
			providerErrorBody(body),
		)
	case http.StatusNotFound:
		return nil, fmt.Errorf(
			"%w: status %d: %s",
			apperr.ErrPaymentProviderNotFound,
			response.StatusCode,
			providerErrorBody(body),
		)
	case http.StatusBadRequest:
		return nil, fmt.Errorf(
			"%w: status %d: %s",
			apperr.ErrPaymentProviderInvalid,
			response.StatusCode,
			providerErrorBody(body),
		)
	default:
		return nil, fmt.Errorf(
			"%w: status %d: %s",
			apperr.ErrPaymentProviderUnavailable,
			response.StatusCode,
			providerErrorBody(body),
		)
	}

	var result refundPaymentResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("%w: decode response: %v", apperr.ErrPaymentProviderInvalid, err)
	}
	if result.RefundNo != input.RefundNo ||
		result.PaymentNo != providerPaymentNo ||
		result.AmountCents != input.AmountCents ||
		result.Status != "succeeded" ||
		strings.TrimSpace(result.ProviderRefundNo) == "" ||
		result.RefundedAt.IsZero() {
		return nil, apperr.ErrPaymentProviderInvalid
	}
	return &model.ProviderRefundResult{
		RefundNo:         result.RefundNo,
		ProviderRefundNo: result.ProviderRefundNo,
		Status:           result.Status,
		AmountCents:      result.AmountCents,
		RefundedAt:       result.RefundedAt.UTC(),
	}, nil
}

func (c *Client) resolveCheckoutURL(value string) (string, error) {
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
