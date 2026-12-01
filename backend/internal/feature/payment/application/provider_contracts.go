package application

import (
	"time"

	"pinshaoshao/internal/feature/payment/domain"
)

type ProviderPaymentRequest struct {
	MerchantOrderNo string
	AmountCents     int64
	Currency        string
	Subject         string
	NotifyURL       string
	ReturnURL       string
	ExpiresIn       time.Duration
	ExpiresAt       time.Time
}

type ProviderPaymentResult struct {
	PaymentNo   string
	MerchantNo  string
	Status      string
	AmountCents int64
	Currency    string
	CheckoutURL string
	ExpiresAt   time.Time
	PaidAt      time.Time
}

type ReconciliationTarget struct {
	PaymentNo                 string
	OrderID                   int
	UserID                    int
	OrderStatus               string
	ProviderTransactionID     string
	ProviderCreateAttemptedAt *time.Time
	Status                    domain.PaymentStatus
	AmountCents               int64
	Attempts                  int
	ManualRetry               bool
	CreatedAt                 time.Time
}

type ProviderCloseTarget struct {
	PaymentNo                 string
	OrderID                   int
	UserID                    int
	Status                    domain.PaymentStatus
	OrderStatus               string
	OrderCreatedAt            time.Time
	AmountCents               int64
	ProviderTransactionID     *string
	ProviderCreateAttemptedAt *time.Time
}

type ProviderRefundRequest struct {
	RefundNo     string
	AmountCents  int64
	Reason       string
	Currency     string
	MerchantNo   string
	ProviderTxID string
}

type ProviderRefundResult struct {
	RefundNo         string
	ProviderRefundNo string
	Status           string
	AmountCents      int64
	RefundedAt       time.Time
}
