package service

import (
	"context"
	"net/http"
	"time"

	"pinshaoshao/internal/mock/payment/model"
	"pinshaoshao/internal/mock/webhookdelivery"
)

type NotificationRepository interface {
	ClaimDue(ctx context.Context, now time.Time, lease time.Duration, limit int) ([]*model.Notification, error)
	MarkSucceeded(ctx context.Context, id int64, now time.Time) error
	MarkFailed(
		ctx context.Context,
		id int64,
		now time.Time,
		nextAttemptAt time.Time,
		lastError string,
	) (model.NotificationStatus, error)
	ListByPaymentNo(ctx context.Context, paymentNo string) ([]*model.Notification, error)
	Retry(ctx context.Context, paymentNo string, now time.Time) (*model.Notification, error)
}

type WebhookSigner interface {
	Sign(timestamp time.Time, body []byte) string
}

type NotificationConfig struct {
	Client      *http.Client
	Signer      WebhookSigner
	Policy      NotifyURLPolicy
	RetryDelays []time.Duration
	Lease       time.Duration
	BatchSize   int
	Clock       func() time.Time
}

type NotificationService struct {
	repository NotificationRepository
	delivery   *webhookdelivery.Service
	now        func() time.Time
}

func NewNotificationService(repository NotificationRepository, config NotificationConfig) *NotificationService {
	if config.Clock == nil {
		config.Clock = time.Now
	}
	service := &NotificationService{
		repository: repository,
		now:        config.Clock,
	}
	service.delivery = webhookdelivery.New(
		paymentDeliveryRepository{repository: repository},
		webhookdelivery.Config{
			Client:        config.Client,
			Signer:        config.Signer,
			Policy:        config.Policy,
			RetryDelays:   config.RetryDelays,
			Lease:         config.Lease,
			BatchSize:     config.BatchSize,
			Clock:         func() time.Time { return service.now() },
			UserAgent:     "pinshaoshao-mockpayment/1.0",
			HeaderPrefix:  "X-MockPay",
			FailureLogMsg: "mock payment webhook delivery failed",
		},
	)
	return service
}

func (s *NotificationService) DeliverDue(ctx context.Context, limit int) error {
	return s.delivery.DeliverDue(ctx, limit)
}

func (s *NotificationService) ListByPaymentNo(
	ctx context.Context,
	paymentNo string,
) ([]*model.Notification, error) {
	return s.repository.ListByPaymentNo(ctx, paymentNo)
}

func (s *NotificationService) Retry(ctx context.Context, paymentNo string) (*model.Notification, error) {
	return s.repository.Retry(ctx, paymentNo, s.now().UTC())
}

type paymentDeliveryRepository struct {
	repository NotificationRepository
}

func (r paymentDeliveryRepository) ClaimDue(
	ctx context.Context,
	now time.Time,
	lease time.Duration,
	limit int,
) ([]*webhookdelivery.Notification, error) {
	notifications, err := r.repository.ClaimDue(ctx, now, lease, limit)
	if err != nil {
		return nil, err
	}
	result := make([]*webhookdelivery.Notification, 0, len(notifications))
	for _, notification := range notifications {
		result = append(result, &webhookdelivery.Notification{
			ID:           notification.ID,
			EventID:      notification.EventID,
			EventType:    notification.EventType,
			TargetURL:    notification.TargetURL,
			Payload:      notification.Payload,
			AttemptCount: notification.AttemptCount,
			MaxAttempts:  notification.MaxAttempts,
		})
	}
	return result, nil
}

func (r paymentDeliveryRepository) MarkSucceeded(
	ctx context.Context,
	id int64,
	now time.Time,
) error {
	return r.repository.MarkSucceeded(ctx, id, now)
}

func (r paymentDeliveryRepository) MarkFailed(
	ctx context.Context,
	id int64,
	now time.Time,
	nextAttemptAt time.Time,
	lastError string,
) (string, error) {
	status, err := r.repository.MarkFailed(ctx, id, now, nextAttemptAt, lastError)
	return string(status), err
}
