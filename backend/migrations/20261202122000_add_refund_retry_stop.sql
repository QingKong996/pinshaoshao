-- +goose Up
ALTER TABLE refunds ADD COLUMN retry_stopped_at TIMESTAMPTZ
    CHECK (retry_stopped_at IS NULL OR status = 'pending');

DROP INDEX idx_refunds_pending_due;
CREATE INDEX idx_refunds_pending_due ON refunds (next_attempt_at, id)
    WHERE status = 'pending' AND retry_stopped_at IS NULL;

-- +goose Down
DROP INDEX idx_refunds_pending_due;
ALTER TABLE refunds DROP COLUMN retry_stopped_at;
CREATE INDEX idx_refunds_pending_due ON refunds (next_attempt_at, id) WHERE status = 'pending';
