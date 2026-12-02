package outbox

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"
)

type workerRepositoryStub struct {
	events      []Event
	claimErr    error
	published   []int64
	failures    []failure
	publishErr  error
	markedDead  bool
	markFailErr error
}

type failure struct {
	eventID     int64
	attempts    int
	maxAttempts int
	availableAt time.Time
	cause       string
	permanent   bool
}

func (s *workerRepositoryStub) Claim(
	context.Context,
	int,
	time.Duration,
) ([]Event, error) {
	return s.events, s.claimErr
}

func (s *workerRepositoryStub) MarkPublished(
	_ context.Context,
	eventID int64,
	attempts int,
) error {
	_ = attempts
	s.published = append(s.published, eventID)
	return s.publishErr
}

func (s *workerRepositoryStub) MarkFailed(
	_ context.Context,
	eventID int64,
	attempts int,
	maxAttempts int,
	availableAt time.Time,
	cause string,
	permanent bool,
) (bool, error) {
	s.failures = append(s.failures, failure{
		eventID:     eventID,
		attempts:    attempts,
		maxAttempts: maxAttempts,
		availableAt: availableAt,
		cause:       cause,
		permanent:   permanent,
	})
	return s.markedDead, s.markFailErr
}

func TestWorkerPublishesSuccessfulEvent(t *testing.T) {
	repository := &workerRepositoryStub{
		events: []Event{{ID: 7, Topic: "known", Attempts: 1}},
	}
	worker := NewWorker(repository, map[string]Handler{
		"known": HandlerFunc(func(context.Context, Event) error {
			return nil
		}),
	}, WorkerConfig{})

	worker.process(context.Background())

	if len(repository.published) != 1 || repository.published[0] != 7 {
		t.Fatalf("published events = %v, want [7]", repository.published)
	}
	if len(repository.failures) != 0 {
		t.Fatalf("failures = %+v, want none", repository.failures)
	}
}

func TestWorkerMarksUnknownTopicAsDead(t *testing.T) {
	repository := &workerRepositoryStub{
		events: []Event{{ID: 7, Topic: "unknown", Attempts: 1}},
	}
	worker := NewWorker(repository, nil, WorkerConfig{MaxAttempts: 3})

	worker.process(context.Background())

	if len(repository.failures) != 1 {
		t.Fatalf("failures = %+v, want one", repository.failures)
	}
	got := repository.failures[0]
	if !got.permanent || got.maxAttempts != 3 || got.eventID != 7 {
		t.Fatalf("failure = %+v", got)
	}
}

func TestWorkerRetriesTransientFailureAndStopsOnPermanentFailure(t *testing.T) {
	transientErr := errors.New("provider unavailable")
	repository := &workerRepositoryStub{
		events: []Event{
			{ID: 7, Topic: "transient", Attempts: 2},
			{ID: 8, Topic: "permanent", Attempts: 1},
		},
	}
	worker := NewWorker(repository, map[string]Handler{
		"transient": HandlerFunc(func(context.Context, Event) error {
			return transientErr
		}),
		"permanent": HandlerFunc(func(context.Context, Event) error {
			return Permanent(errors.New("invalid payload"))
		}),
	}, WorkerConfig{MaxAttempts: 5})

	worker.process(context.Background())

	if len(repository.failures) != 2 {
		t.Fatalf("failures = %+v, want two", repository.failures)
	}
	if repository.failures[0].permanent {
		t.Fatalf("transient failure marked permanent: %+v", repository.failures[0])
	}
	if !repository.failures[1].permanent {
		t.Fatalf("permanent failure marked transient: %+v", repository.failures[1])
	}
	if repository.failures[0].cause != transientErr.Error() {
		t.Fatalf("failure cause = %q", repository.failures[0].cause)
	}
}

func TestWorkerAlertsOnlyOnPersistedDeadLetter(t *testing.T) {
	previousLogger := slog.Default()
	var output bytes.Buffer
	slog.SetDefault(slog.New(slog.NewJSONHandler(&output, nil)))
	t.Cleanup(func() { slog.SetDefault(previousLogger) })

	for _, testCase := range []struct {
		name        string
		attempts    int
		markedDead  bool
		markFailErr error
	}{
		{name: "scheduled retry", attempts: 1},
		{name: "retry budget exhausted", attempts: 2, markedDead: true},
		{name: "stale claim", attempts: 2},
		{name: "write failed", attempts: 2, markFailErr: errors.New("database unavailable")},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			output.Reset()
			repository := &workerRepositoryStub{
				events: []Event{{
					ID:          42,
					Topic:       TopicPaymentRefundDuplicate,
					AggregateID: 17,
					Attempts:    testCase.attempts,
				}},
				markedDead:  testCase.markedDead,
				markFailErr: testCase.markFailErr,
			}
			worker := NewWorker(repository, map[string]Handler{
				TopicPaymentRefundDuplicate: HandlerFunc(func(context.Context, Event) error {
					return errors.New("provider unavailable")
				}),
			}, WorkerConfig{MaxAttempts: 2})

			worker.process(context.Background())

			alertCount := strings.Count(output.String(), `"alert":"outbox_event_dead"`)
			if testCase.markedDead {
				if alertCount != 1 || !strings.Contains(output.String(), `"event_id":42`) ||
					!strings.Contains(output.String(), `"aggregate_id":17`) {
					t.Fatalf("missing dead-letter alert or identifiers: %s", output.String())
				}
			} else if alertCount != 0 {
				t.Fatalf("unexpected dead-letter alert: %s", output.String())
			}
		})
	}
}

func TestWorkerBackoffIsBounded(t *testing.T) {
	if got := backoff(1); got != time.Second {
		t.Fatalf("backoff(1) = %s, want 1s", got)
	}
	if got := backoff(2); got != 2*time.Second {
		t.Fatalf("backoff(2) = %s, want 2s", got)
	}
	if got := backoff(100); got != maxBackoff {
		t.Fatalf("backoff(100) = %s, want %s", got, maxBackoff)
	}
}
