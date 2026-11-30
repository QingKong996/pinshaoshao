package model

import (
	"encoding/json"
	"time"

	"pinshaoshao/internal/mock/webhookstore"
)

const (
	DefaultNotificationMaxAttempts = webhookstore.DefaultMaxAttempts
	EventTypePaymentPaid           = "payment.paid"
)

type NotificationStatus = webhookstore.Status

const (
	NotificationStatusPending    = webhookstore.StatusPending
	NotificationStatusDelivering = webhookstore.StatusDelivering
	NotificationStatusSucceeded  = webhookstore.StatusSucceeded
	NotificationStatusExhausted  = webhookstore.StatusExhausted
)

type Notification = webhookstore.Record

type PaymentEvent struct {
	ID         string           `json:"id"`
	Type       string           `json:"type"`
	OccurredAt time.Time        `json:"occurred_at"`
	Data       PaymentEventData `json:"data"`
}

type PaymentEventData struct {
	PaymentNo       string        `json:"payment_no"`
	MerchantOrderNo string        `json:"merchant_order_no"`
	Status          PaymentStatus `json:"status"`
	AmountCents     int64         `json:"amount_cents"`
	Currency        string        `json:"currency"`
	Subject         string        `json:"subject"`
	PaidAt          time.Time     `json:"paid_at"`
}

func PaymentPaidPayload(eventID string, payment *Payment, now time.Time) ([]byte, error) {
	paidAt := now.UTC()
	if payment.PaidAt != nil {
		paidAt = payment.PaidAt.UTC()
	}
	return json.Marshal(PaymentEvent{
		ID:         eventID,
		Type:       EventTypePaymentPaid,
		OccurredAt: paidAt,
		Data: PaymentEventData{
			PaymentNo:       payment.PaymentNo,
			MerchantOrderNo: payment.MerchantOrderNo,
			Status:          payment.Status,
			AmountCents:     payment.AmountCents,
			Currency:        payment.Currency,
			Subject:         payment.Subject,
			PaidAt:          paidAt,
		},
	})
}

func NewPaidNotification(
	eventID string,
	payment *Payment,
	payload []byte,
	maxAttempts int,
	now time.Time,
) *webhookstore.Record {
	now = now.UTC()
	return &webhookstore.Record{
		EventID:       eventID,
		ParentID:      payment.ID,
		EventType:     EventTypePaymentPaid,
		TargetURL:     payment.NotifyURL,
		Payload:       payload,
		Status:        webhookstore.StatusPending,
		MaxAttempts:   maxAttempts,
		NextAttemptAt: now,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
}
