package domain

import (
	"time"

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
		return ErrPaymentConflict
	case PaymentStatusPending, PaymentStatusClosed:
		// A signed provider callback remains authoritative after local close:
		// the channel may have completed payment before processing the close.
		if p.ProviderTransactionID != nil && *p.ProviderTransactionID != providerTransactionID {
			return ErrPaymentConflict
		}
		paidAt = paidAt.UTC()
		p.Status = PaymentStatusSucceeded
		p.ProviderTransactionID = &providerTransactionID
		p.PaidAt = &paidAt
		p.UpdatedAt = paidAt
		return nil
	default:
		return ErrPaymentConflict
	}
}

func (p *Payment) MatchAmount(amountCents int64) error {
	if p.AmountCents != amountCents {
		return ErrPaymentConflict
	}
	return nil
}

type Settlement struct {
	Changed         bool
	DuplicateRefund *DuplicateRefund
}

func (p *Payment) Settle(callback PaidCallback) (Settlement, error) {
	if err := p.MatchAmount(callback.AmountCents); err != nil {
		return Settlement{}, err
	}
	if p.Status == PaymentStatusSucceeded {
		if p.ProviderTransactionID == nil {
			return Settlement{}, ErrPaymentConflict
		}
		if *p.ProviderTransactionID != callback.ProviderTransactionID {
			refund := NewDuplicateRefund(p, callback.ProviderTransactionID)
			return Settlement{DuplicateRefund: &refund}, nil
		}
		return Settlement{}, nil
	}
	if err := p.MarkSucceeded(callback.ProviderTransactionID, callback.PaidAt); err != nil {
		return Settlement{}, err
	}
	return Settlement{Changed: true}, nil
}

func (p *Payment) MarkClosed(closedAt time.Time) error {
	switch p.Status {
	case PaymentStatusClosed:
		return nil
	case PaymentStatusSucceeded:
		return ErrPaymentConflict
	case PaymentStatusPending:
		p.Status = PaymentStatusClosed
		p.UpdatedAt = closedAt.UTC()
		return nil
	default:
		return ErrPaymentConflict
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
