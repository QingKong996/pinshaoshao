package model

import (
	"time"

	"pinshaoshao/internal/feature/payment/apperr"

	"github.com/google/uuid"
)

const (
	ProviderMockPay = "mockpay"
	CurrencyCNY     = "CNY"
)

type PaymentStatus string

const (
	PaymentStatusPending   PaymentStatus = "pending"
	PaymentStatusSucceeded PaymentStatus = "succeeded"
	PaymentStatusClosed    PaymentStatus = "closed"
)

type Payment struct {
	ID                        int64
	PaymentNo                 string
	OrderID                   int
	Provider                  string
	ProviderTransactionID     *string
	ProviderCreateAttemptedAt *time.Time
	AwaitingProviderResult    bool
	Status                    PaymentStatus
	AmountCents               int64
	OrderExpiresAt            time.Time
	PaidAt                    *time.Time
	CreatedAt                 time.Time
	UpdatedAt                 time.Time
	Refund                    *Refund
}

func (p *Payment) MarkSucceeded(providerTransactionID string, paidAt time.Time) error {
	switch p.Status {
	case PaymentStatusSucceeded:
		if p.ProviderTransactionID != nil && *p.ProviderTransactionID == providerTransactionID {
			return nil
		}
		return apperr.ErrPaymentConflict
	case PaymentStatusClosed:
		// A signed provider callback remains authoritative after local close:
		// the channel may have completed payment before processing the close.
		if p.ProviderTransactionID != nil && *p.ProviderTransactionID != providerTransactionID {
			return apperr.ErrPaymentConflict
		}
		paidAt = paidAt.UTC()
		p.Status = PaymentStatusSucceeded
		p.ProviderTransactionID = &providerTransactionID
		p.PaidAt = &paidAt
		p.UpdatedAt = paidAt
		return nil
	case PaymentStatusPending:
		if p.ProviderTransactionID != nil && *p.ProviderTransactionID != providerTransactionID {
			return apperr.ErrPaymentConflict
		}
		paidAt = paidAt.UTC()
		p.Status = PaymentStatusSucceeded
		p.ProviderTransactionID = &providerTransactionID
		p.PaidAt = &paidAt
		p.UpdatedAt = paidAt
		return nil
	default:
		return apperr.ErrPaymentConflict
	}
}

func (p *Payment) MarkClosed(closedAt time.Time) error {
	switch p.Status {
	case PaymentStatusClosed:
		return nil
	case PaymentStatusSucceeded:
		return apperr.ErrPaymentConflict
	case PaymentStatusPending:
		p.Status = PaymentStatusClosed
		p.UpdatedAt = closedAt.UTC()
		return nil
	default:
		return apperr.ErrPaymentConflict
	}
}

type PaidCallback struct {
	EventID               string
	EventType             string
	ProviderTransactionID string
	PaymentNo             string
	AmountCents           int64
	Currency              string
	PaidAt                time.Time
}

type DuplicateRefund struct {
	PaymentID             int64
	PaymentNo             string
	ProviderTransactionID string
	RefundNo              string
	AmountCents           int64
	Currency              string
}

func NewDuplicateRefund(
	payment *Payment,
	providerTransactionID string,
) DuplicateRefund {
	return DuplicateRefund{
		PaymentID:             payment.ID,
		PaymentNo:             payment.PaymentNo,
		ProviderTransactionID: providerTransactionID,
		RefundNo: uuid.NewSHA1(
			uuid.NameSpaceURL,
			[]byte("pinshaoshao:duplicate-refund:"+payment.PaymentNo+":"+providerTransactionID),
		).String(),
		AmountCents: payment.AmountCents,
		Currency:    CurrencyCNY,
	}
}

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
	Status                    PaymentStatus
	AmountCents               int64
	Attempts                  int
	ManualRetry               bool
	CreatedAt                 time.Time
}

type ProviderCloseTarget struct {
	PaymentNo                 string
	OrderID                   int
	UserID                    int
	Status                    PaymentStatus
	OrderStatus               string
	OrderCreatedAt            time.Time
	AmountCents               int64
	ProviderTransactionID     *string
	ProviderCreateAttemptedAt *time.Time
}
