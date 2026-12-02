package webhookdelivery

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"pinshaoshao/internal/webhooksig"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}

type allowAllPolicy struct{}

func (allowAllPolicy) Allows(string) bool { return true }

type stubRepository struct {
	due           []*Notification
	succeededID   int64
	failedID      int64
	failedNextAt  time.Time
	failedMessage string
}

func (r *stubRepository) ClaimDue(context.Context, time.Time, time.Duration, int) ([]*Notification, error) {
	return r.due, nil
}

func (r *stubRepository) MarkSucceeded(_ context.Context, id int64, _ int64, _ time.Time) error {
	r.succeededID = id
	return nil
}

func (r *stubRepository) MarkFailed(
	_ context.Context,
	id int64,
	_ int64,
	_ time.Time,
	nextAttemptAt time.Time,
	lastError string,
) (string, error) {
	r.failedID = id
	r.failedNextAt = nextAttemptAt
	r.failedMessage = lastError
	return "pending", nil
}

func TestTruncateErrorKeepsValidUTF8(t *testing.T) {
	value := strings.Repeat("a", maxErrorMessageLength-1) +
		"汉" +
		strings.Repeat("b", 10)

	truncated := truncateError(value)

	if !utf8.ValidString(truncated) {
		t.Fatalf("truncated error is not valid UTF-8: %q", truncated)
	}
	if len(truncated) > maxErrorMessageLength {
		t.Fatalf("truncated length = %d, want <= %d", len(truncated), maxErrorMessageLength)
	}
}

func TestNotificationDeliveryIsSigned(t *testing.T) {
	const signingKey = "integration-test-signing-key"
	now := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
	payload := []byte(`{"id":"event-1","type":"payment.paid"}`)
	var receivedBody []byte

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, request *http.Request) {
		var err error
		receivedBody, err = io.ReadAll(request.Body)
		if err != nil {
			t.Fatalf("read callback body: %v", err)
		}
		if got := request.Header.Get("X-MockPay-Event-Id"); got != "event-1" {
			t.Fatalf("event id header = %q", got)
		}
		if got := request.Header.Get("X-MockPay-Delivery-Attempt"); got != "1" {
			t.Fatalf("attempt header = %q, want 1", got)
		}
		timestamp := request.Header.Get("X-MockPay-Timestamp")
		if _, err := strconv.ParseInt(timestamp, 10, 64); err != nil {
			t.Fatalf("timestamp header = %q", timestamp)
		}
		if err := webhooksig.Verify(
			signingKey,
			timestamp,
			request.Header.Get("X-MockPay-Signature"),
			receivedBody,
			now,
			time.Minute,
		); err != nil {
			t.Fatalf("verify callback signature: %v", err)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	repository := &stubRepository{
		due: []*Notification{{
			ID:           9,
			EventID:      "event-1",
			EventType:    "payment.paid",
			TargetURL:    server.URL,
			Payload:      payload,
			AttemptCount: 1,
			MaxAttempts:  3,
		}},
	}
	service := New(repository, Config{
		Signer:       webhooksig.NewSigner(signingKey),
		Policy:       allowAllPolicy{},
		Clock:        func() time.Time { return now },
		HeaderPrefix: "X-MockPay",
	})

	if err := service.DeliverDue(context.Background(), 10); err != nil {
		t.Fatalf("deliver notification: %v", err)
	}
	if !strings.EqualFold(string(receivedBody), string(payload)) {
		t.Fatalf("callback body = %s, want %s", receivedBody, payload)
	}
	if repository.succeededID != 9 {
		t.Fatalf("succeeded id = %d, want 9", repository.succeededID)
	}
}

func TestNotificationFailureSchedulesRetryAndRedactsBody(t *testing.T) {
	const responseBody = "sensitive callback response"
	now := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, responseBody, http.StatusServiceUnavailable)
	}))
	defer server.Close()

	repository := &stubRepository{
		due: []*Notification{{
			ID:           10,
			EventID:      "event-2",
			EventType:    "payment.paid",
			TargetURL:    server.URL,
			Payload:      []byte(`{"id":"event-2"}`),
			AttemptCount: 2,
			MaxAttempts:  3,
		}},
	}
	service := New(repository, Config{
		Signer:      webhooksig.NewSigner("test-signing-key"),
		Policy:      allowAllPolicy{},
		RetryDelays: []time.Duration{time.Second, 5 * time.Second},
		Clock:       func() time.Time { return now },
	})

	if err := service.DeliverDue(context.Background(), 10); err != nil {
		t.Fatalf("deliver notification: %v", err)
	}
	if repository.failedID != 10 {
		t.Fatalf("failed id = %d, want 10", repository.failedID)
	}
	if !repository.failedNextAt.Equal(now.Add(5 * time.Second)) {
		t.Fatalf("next attempt = %s, want %s", repository.failedNextAt, now.Add(5*time.Second))
	}
	if !strings.Contains(repository.failedMessage, "503") {
		t.Fatalf("failure message = %q, want status code", repository.failedMessage)
	}
	if strings.Contains(repository.failedMessage, responseBody) {
		t.Fatalf("failure message leaked response body: %q", repository.failedMessage)
	}
}

func TestNotificationFailureDoesNotPersistRequestError(t *testing.T) {
	now := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
	repository := &stubRepository{
		due: []*Notification{{
			ID:           11,
			EventID:      "event-3",
			EventType:    "payment.paid",
			TargetURL:    "https://allowed.example/webhook?token=sensitive",
			Payload:      []byte(`{"id":"event-3"}`),
			AttemptCount: 1,
			MaxAttempts:  3,
		}},
	}
	service := New(repository, Config{
		Client: &http.Client{
			Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
				return nil, fmt.Errorf("request to %s failed", request.URL)
			}),
		},
		Signer: webhooksig.NewSigner("test-signing-key"),
		Policy: allowAllPolicy{},
		Clock:  func() time.Time { return now },
	})

	if err := service.DeliverDue(context.Background(), 10); err != nil {
		t.Fatalf("deliver notification: %v", err)
	}
	if repository.failedMessage != "webhook request failed" {
		t.Fatalf("failure message = %q, want sanitized summary", repository.failedMessage)
	}
	if strings.Contains(repository.failedMessage, "token") {
		t.Fatalf("failure message leaked request URL: %q", repository.failedMessage)
	}
}
