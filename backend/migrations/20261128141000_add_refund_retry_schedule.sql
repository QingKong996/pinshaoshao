-- +goose Up
ALTER TABLE refunds
    ADD COLUMN attempts INTEGER NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    ADD COLUMN next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT now();

DROP INDEX idx_refunds_pending;

CREATE INDEX idx_refunds_pending_due
    ON refunds(next_attempt_at, id)
    WHERE status = 'pending';

-- +goose Down
DROP INDEX idx_refunds_pending_due;

CREATE INDEX idx_refunds_pending
    ON refunds(created_at, id)
    WHERE status = 'pending';

ALTER TABLE refunds
    DROP COLUMN next_attempt_at,
    DROP COLUMN attempts;
