package webhookstore

import (
	"context"
	"errors"
	"fmt"
	"time"

	"pinshaoshao/internal/database"
	"pinshaoshao/internal/mock/webhookdelivery"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const DefaultMaxAttempts = 7

type Status string

const (
	StatusPending    Status = "pending"
	StatusDelivering Status = "delivering"
	StatusSucceeded  Status = "succeeded"
	StatusExhausted  Status = "exhausted"
)

type Record struct {
	ID            int64
	EventID       string
	ParentID      int64
	EventType     string
	TargetURL     string
	Payload       []byte
	Status        Status
	AttemptCount  int
	MaxAttempts   int
	NextAttemptAt time.Time
	LockedUntil   *time.Time
	LastAttemptAt *time.Time
	DeliveredAt   *time.Time
	LastError     *string
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

type Schema struct {
	Table           string
	StatusEnum      string
	ParentIDColumn  string
	ParentTable     string
	ParentKeyColumn string
	ErrNotFound     error
	ErrNotRetryable error
}

type NotificationResponse struct {
	ID            int64      `json:"id"`
	EventID       string     `json:"event_id"`
	EventType     string     `json:"event_type"`
	TargetURL     string     `json:"target_url"`
	Status        string     `json:"status"`
	AttemptCount  int        `json:"attempt_count"`
	MaxAttempts   int        `json:"max_attempts"`
	NextAttemptAt time.Time  `json:"next_attempt_at"`
	LastAttemptAt *time.Time `json:"last_attempt_at"`
	DeliveredAt   *time.Time `json:"delivered_at"`
	LastError     *string    `json:"last_error"`
	CreatedAt     time.Time  `json:"created_at"`
	UpdatedAt     time.Time  `json:"updated_at"`
}

type NotificationListResponse struct {
	Items []NotificationResponse `json:"items"`
}

func NewNotificationResponse(record *Record) NotificationResponse {
	return NotificationResponse{
		ID:            record.ID,
		EventID:       record.EventID,
		EventType:     record.EventType,
		TargetURL:     record.TargetURL,
		Status:        string(record.Status),
		AttemptCount:  record.AttemptCount,
		MaxAttempts:   record.MaxAttempts,
		NextAttemptAt: record.NextAttemptAt,
		LastAttemptAt: record.LastAttemptAt,
		DeliveredAt:   record.DeliveredAt,
		LastError:     record.LastError,
		CreatedAt:     record.CreatedAt,
		UpdatedAt:     record.UpdatedAt,
	}
}

func NewNotificationListResponse(records []*Record) NotificationListResponse {
	items := make([]NotificationResponse, 0, len(records))
	for _, record := range records {
		items = append(items, NewNotificationResponse(record))
	}
	return NotificationListResponse{Items: items}
}

type Repository struct {
	pool             *pgxpool.Pool
	schema           Schema
	columns          string
	qualifiedColumns string
}

func NewRepository(pool *pgxpool.Pool, schema Schema) *Repository {
	columns := fmt.Sprintf(
		`id, event_id::text, %s, event_type, target_url, payload,
status::text, attempt_count, max_attempts, next_attempt_at, locked_until,
last_attempt_at, delivered_at, last_error, created_at, updated_at`,
		schema.ParentIDColumn,
	)
	qualifiedColumns := fmt.Sprintf(
		`notification.id, notification.event_id::text,
notification.%s, notification.event_type, notification.target_url, notification.payload,
notification.status::text, notification.attempt_count, notification.max_attempts,
notification.next_attempt_at, notification.locked_until, notification.last_attempt_at,
notification.delivered_at, notification.last_error, notification.created_at, notification.updated_at`,
		schema.ParentIDColumn,
	)
	return &Repository{
		pool:             pool,
		schema:           schema,
		columns:          columns,
		qualifiedColumns: qualifiedColumns,
	}
}

func (r *Repository) Create(ctx context.Context, db database.DBTX, record *Record) error {
	query := fmt.Sprintf(
		`INSERT INTO %s
    (event_id, %s, event_type, target_url, payload, status, attempt_count,
     max_attempts, next_attempt_at, created_at, updated_at)
VALUES ($1::uuid, $2, $3, $4, $5::jsonb, $6::%s, $7, $8, $9, $10, $10)
RETURNING id`,
		r.schema.Table,
		r.schema.ParentIDColumn,
		r.schema.StatusEnum,
	)
	if err := db.QueryRow(
		ctx,
		query,
		record.EventID,
		record.ParentID,
		record.EventType,
		record.TargetURL,
		string(record.Payload),
		record.Status,
		record.AttemptCount,
		record.MaxAttempts,
		record.NextAttemptAt,
		record.CreatedAt,
	).Scan(&record.ID); err != nil {
		return fmt.Errorf("insert %s notification: %w", r.schema.Table, err)
	}
	return nil
}

func (r *Repository) ClaimDue(
	ctx context.Context,
	now time.Time,
	lease time.Duration,
	limit int,
) ([]*webhookdelivery.Notification, error) {
	if limit <= 0 {
		return nil, nil
	}

	notifications := make([]*webhookdelivery.Notification, 0, limit)
	err := pgx.BeginTxFunc(ctx, r.pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		recoverQuery := fmt.Sprintf(
			`UPDATE %s
SET status = 'exhausted',
    locked_until = NULL,
    last_error = COALESCE(last_error, 'delivery lease expired after the final attempt'),
    updated_at = $1
WHERE attempt_count >= max_attempts
  AND (
      status = 'pending'
      OR (status = 'delivering' AND locked_until <= $1)
  )`,
			r.schema.Table,
		)
		if _, err := tx.Exec(ctx, recoverQuery, now); err != nil {
			return err
		}

		claimQuery := fmt.Sprintf(
			`WITH due AS (
    SELECT id
    FROM %s
    WHERE (
        (status = 'pending' AND next_attempt_at <= $1)
        OR (status = 'delivering' AND locked_until <= $1)
    )
      AND attempt_count < max_attempts
    ORDER BY next_attempt_at, id
    LIMIT $3
    FOR UPDATE SKIP LOCKED
)
UPDATE %s AS notification
SET status = 'delivering',
    attempt_count = attempt_count + 1,
    claim_version = claim_version + 1,
    locked_until = $1 + make_interval(secs => $2),
    last_attempt_at = $1,
    updated_at = $1
FROM due
WHERE notification.id = due.id
RETURNING %s, notification.claim_version`,
			r.schema.Table,
			r.schema.Table,
			r.qualifiedColumns,
		)

		rows, err := tx.Query(ctx, claimQuery, now, lease.Seconds(), limit)
		if err != nil {
			return err
		}
		defer rows.Close()

		for rows.Next() {
			var claimVersion int64
			record, err := scanRecord(rows, &claimVersion)
			if err != nil {
				return err
			}
			notifications = append(notifications, &webhookdelivery.Notification{
				ID:           record.ID,
				EventID:      record.EventID,
				EventType:    record.EventType,
				TargetURL:    record.TargetURL,
				Payload:      record.Payload,
				AttemptCount: record.AttemptCount,
				MaxAttempts:  record.MaxAttempts,
				ClaimVersion: claimVersion,
			})
		}
		return rows.Err()
	})
	if err != nil {
		return nil, fmt.Errorf("claim %s notifications: %w", r.schema.Table, err)
	}
	return notifications, nil
}

func (r *Repository) MarkSucceeded(ctx context.Context, id int64, claimVersion int64, now time.Time) error {
	query := fmt.Sprintf(
		`UPDATE %s
SET status = 'succeeded',
    delivered_at = $2,
    locked_until = NULL,
    last_error = NULL,
    updated_at = $2
WHERE id = $1 AND status = 'delivering' AND claim_version = $3`,
		r.schema.Table,
	)
	if _, err := r.pool.Exec(ctx, query, id, now, claimVersion); err != nil {
		return fmt.Errorf("mark %s notification succeeded: %w", r.schema.Table, err)
	}
	return nil
}

func (r *Repository) MarkFailed(
	ctx context.Context,
	id int64,
	claimVersion int64,
	now time.Time,
	nextAttemptAt time.Time,
	lastError string,
) (string, error) {
	query := fmt.Sprintf(
		`UPDATE %s
SET status = CASE
        WHEN attempt_count >= max_attempts THEN 'exhausted'::%s
        ELSE 'pending'::%s
    END,
    next_attempt_at = $3,
    locked_until = NULL,
    last_error = $4,
    updated_at = $2
WHERE id = $1 AND status = 'delivering' AND claim_version = $5
RETURNING status::text`,
		r.schema.Table,
		r.schema.StatusEnum,
		r.schema.StatusEnum,
	)

	var status string
	if err := r.pool.QueryRow(ctx, query, id, now, nextAttemptAt, lastError, claimVersion).Scan(&status); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", nil
		}
		return "", fmt.Errorf("mark %s notification failed: %w", r.schema.Table, err)
	}
	return status, nil
}

func (r *Repository) ListByParentKey(ctx context.Context, parentKey string) ([]*Record, error) {
	query := fmt.Sprintf(
		`SELECT %s
FROM %s AS notification
JOIN %s AS parent ON parent.id = notification.%s
WHERE parent.%s = $1::uuid
ORDER BY notification.id`,
		r.qualifiedColumns,
		r.schema.Table,
		r.schema.ParentTable,
		r.schema.ParentIDColumn,
		r.schema.ParentKeyColumn,
	)
	rows, err := r.pool.Query(ctx, query, parentKey)
	if err != nil {
		return nil, fmt.Errorf("list %s notifications: %w", r.schema.Table, err)
	}
	defer rows.Close()

	records := make([]*Record, 0)
	for rows.Next() {
		record, err := scanRecord(rows)
		if err != nil {
			return nil, err
		}
		records = append(records, record)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return records, nil
}

func (r *Repository) RetryByEventType(
	ctx context.Context,
	parentKey string,
	eventType string,
	now time.Time,
) (*Record, error) {
	return r.retry(ctx, "notification.event_type = $2", parentKey, eventType, now)
}

func (r *Repository) RetryByID(
	ctx context.Context,
	parentKey string,
	notificationID int64,
	now time.Time,
) (*Record, error) {
	return r.retry(ctx, "notification.id = $2", parentKey, notificationID, now)
}

func (r *Repository) retry(
	ctx context.Context,
	predicate string,
	parentKey string,
	filterArg any,
	now time.Time,
) (*Record, error) {
	var result *Record
	err := pgx.BeginTxFunc(ctx, r.pool, pgx.TxOptions{IsoLevel: pgx.ReadCommitted}, func(tx pgx.Tx) error {
		lockQuery := fmt.Sprintf(
			`SELECT %s
FROM %s AS notification
JOIN %s AS parent ON parent.id = notification.%s
WHERE parent.%s = $1::uuid AND %s
FOR UPDATE OF notification`,
			r.qualifiedColumns,
			r.schema.Table,
			r.schema.ParentTable,
			r.schema.ParentIDColumn,
			r.schema.ParentKeyColumn,
			predicate,
		)
		record, err := scanRecord(tx.QueryRow(ctx, lockQuery, parentKey, filterArg))
		if errors.Is(err, pgx.ErrNoRows) {
			return r.schema.ErrNotFound
		}
		if err != nil {
			return err
		}
		if record.Status != StatusExhausted {
			return r.schema.ErrNotRetryable
		}

		updateQuery := fmt.Sprintf(
			`UPDATE %s
SET status = 'pending',
    attempt_count = 0,
    next_attempt_at = $2,
    locked_until = NULL,
    last_attempt_at = NULL,
    delivered_at = NULL,
    last_error = NULL,
    updated_at = $2
WHERE id = $1
RETURNING %s`,
			r.schema.Table,
			r.columns,
		)
		record, err = scanRecord(tx.QueryRow(ctx, updateQuery, record.ID, now.UTC()))
		if err != nil {
			return err
		}
		result = record
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("retry %s notification: %w", r.schema.Table, err)
	}
	return result, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanRecord(row rowScanner, additionalColumns ...any) (*Record, error) {
	var record Record
	var status string
	columns := []any{
		&record.ID,
		&record.EventID,
		&record.ParentID,
		&record.EventType,
		&record.TargetURL,
		&record.Payload,
		&status,
		&record.AttemptCount,
		&record.MaxAttempts,
		&record.NextAttemptAt,
		&record.LockedUntil,
		&record.LastAttemptAt,
		&record.DeliveredAt,
		&record.LastError,
		&record.CreatedAt,
		&record.UpdatedAt,
	}
	if err := row.Scan(append(columns, additionalColumns...)...); err != nil {
		return nil, err
	}
	record.Status = Status(status)
	return &record, nil
}
