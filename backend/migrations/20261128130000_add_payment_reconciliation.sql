-- +goose Up
ALTER TABLE payments
    ADD COLUMN reconciliation_next_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    ADD COLUMN reconciliation_attempts INTEGER NOT NULL DEFAULT 0
        CHECK (reconciliation_attempts >= 0),
    ADD COLUMN reconciliation_stopped_at TIMESTAMPTZ,
    ADD COLUMN reconciliation_last_error TEXT;

CREATE INDEX idx_payments_reconciliation_due
    ON payments(reconciliation_next_at, id)
    WHERE status IN ('pending', 'closed')
      AND provider_transaction_id IS NOT NULL
      AND reconciliation_stopped_at IS NULL;

-- +goose Down
DROP INDEX idx_payments_reconciliation_due;

ALTER TABLE payments
    DROP COLUMN reconciliation_last_error,
    DROP COLUMN reconciliation_stopped_at,
    DROP COLUMN reconciliation_attempts,
    DROP COLUMN reconciliation_next_at;
