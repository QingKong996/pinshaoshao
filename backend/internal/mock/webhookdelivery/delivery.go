package webhookdelivery

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	defaultBatchSize       = 20
	defaultLease           = 30 * time.Second
	defaultHTTPTimeout     = 5 * time.Second
	maxResponseDrainLength = 1000
	maxErrorMessageLength  = 1000
)

var defaultRetryDelays = []time.Duration{
	time.Second,
	5 * time.Second,
	30 * time.Second,
	2 * time.Minute,
	10 * time.Minute,
	30 * time.Minute,
}

type Notification struct {
	ID           int64
	EventID      string
	EventType    string
	TargetURL    string
	Payload      []byte
	AttemptCount int
	MaxAttempts  int
	ClaimVersion int64
}

type Repository interface {
	ClaimDue(
		ctx context.Context,
		now time.Time,
		lease time.Duration,
		limit int,
	) ([]*Notification, error)
	MarkSucceeded(ctx context.Context, id int64, claimVersion int64, now time.Time) error
	MarkFailed(
		ctx context.Context,
		id int64,
		claimVersion int64,
		now time.Time,
		nextAttemptAt time.Time,
		lastError string,
	) (string, error)
}

type Signer interface {
	Sign(timestamp time.Time, body []byte) string
}

type URLPolicy interface {
	Allows(string) bool
}

type Config struct {
	Client        *http.Client
	Signer        Signer
	Policy        URLPolicy
	RetryDelays   []time.Duration
	Lease         time.Duration
	BatchSize     int
	Clock         func() time.Time
	UserAgent     string
	HeaderPrefix  string
	FailureLogMsg string
}

type Service struct {
	repository    Repository
	client        *http.Client
	signer        Signer
	policy        URLPolicy
	retryDelays   []time.Duration
	lease         time.Duration
	batchSize     int
	now           func() time.Time
	userAgent     string
	headerPrefix  string
	failureLogMsg string
}

func New(repository Repository, config Config) *Service {
	if config.Client == nil {
		config.Client = &http.Client{
			Timeout: defaultHTTPTimeout,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
	}
	if len(config.RetryDelays) == 0 {
		config.RetryDelays = defaultRetryDelays
	}
	if config.Policy == nil {
		config.Policy = denyAllURLs{}
	}
	if config.Lease <= 0 {
		config.Lease = defaultLease
	}
	if config.BatchSize <= 0 {
		config.BatchSize = defaultBatchSize
	}
	if config.Clock == nil {
		config.Clock = time.Now
	}
	return &Service{
		repository:    repository,
		client:        config.Client,
		signer:        config.Signer,
		policy:        config.Policy,
		retryDelays:   config.RetryDelays,
		lease:         config.Lease,
		batchSize:     config.BatchSize,
		now:           config.Clock,
		userAgent:     config.UserAgent,
		headerPrefix:  config.HeaderPrefix,
		failureLogMsg: config.FailureLogMsg,
	}
}

func (s *Service) DeliverDue(ctx context.Context, limit int) error {
	if limit <= 0 {
		limit = s.batchSize
	}
	notifications, err := s.repository.ClaimDue(ctx, s.now().UTC(), s.lease, limit)
	if err != nil {
		return err
	}
	for _, notification := range notifications {
		if err := s.deliver(ctx, notification); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) deliver(ctx context.Context, notification *Notification) error {
	now := s.now().UTC()
	if !s.policy.Allows(notification.TargetURL) {
		return s.finishFailure(
			ctx,
			notification,
			now,
			errors.New("notification target URL is not allowed"),
		)
	}
	request, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		notification.TargetURL,
		bytes.NewReader(notification.Payload),
	)
	if err != nil {
		return s.finishFailure(ctx, notification, now, errors.New("webhook request is invalid"))
	}

	timestamp := strconv.FormatInt(now.Unix(), 10)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("User-Agent", s.userAgent)
	request.Header.Set(s.headerPrefix+"-Event-Id", notification.EventID)
	request.Header.Set(s.headerPrefix+"-Event-Type", notification.EventType)
	request.Header.Set(s.headerPrefix+"-Timestamp", timestamp)
	request.Header.Set(s.headerPrefix+"-Signature", s.signer.Sign(now, notification.Payload))
	request.Header.Set(s.headerPrefix+"-Delivery-Attempt", strconv.Itoa(notification.AttemptCount))

	response, err := s.client.Do(request)
	if err != nil {
		return s.finishFailure(ctx, notification, now, errors.New("webhook request failed"))
	}
	defer response.Body.Close()

	if response.StatusCode >= http.StatusOK && response.StatusCode < http.StatusMultipleChoices {
		if _, err := io.Copy(io.Discard, io.LimitReader(response.Body, maxResponseDrainLength)); err != nil {
			return fmt.Errorf("drain notification response: %w", err)
		}
		return s.repository.MarkSucceeded(ctx, notification.ID, notification.ClaimVersion, now)
	}

	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, maxResponseDrainLength))
	return s.finishFailure(
		ctx,
		notification,
		now,
		fmt.Errorf("webhook returned %d", response.StatusCode),
	)
}

func (s *Service) finishFailure(
	ctx context.Context,
	notification *Notification,
	now time.Time,
	deliveryErr error,
) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	status, err := s.repository.MarkFailed(
		ctx,
		notification.ID,
		notification.ClaimVersion,
		now,
		now.Add(s.retryDelay(notification.AttemptCount)),
		truncateError(deliveryErr.Error()),
	)
	if err != nil || status == "" {
		return err
	}
	slog.WarnContext(
		ctx,
		s.failureLogMsg,
		"event_id", notification.EventID,
		"attempt", notification.AttemptCount,
		"status", status,
		"error", deliveryErr,
	)
	return nil
}

func (s *Service) retryDelay(attempt int) time.Duration {
	if attempt < 1 {
		attempt = 1
	}
	index := attempt - 1
	if index >= len(s.retryDelays) {
		index = len(s.retryDelays) - 1
	}
	return s.retryDelays[index]
}

func truncateError(value string) string {
	value = strings.TrimSpace(value)
	if len(value) <= maxErrorMessageLength {
		return value
	}
	value = value[:maxErrorMessageLength]
	for !utf8.ValidString(value) {
		value = value[:len(value)-1]
	}
	return value
}

type denyAllURLs struct{}

func (denyAllURLs) Allows(string) bool {
	return false
}
