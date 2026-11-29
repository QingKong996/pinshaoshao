-- +goose Up
ALTER TABLE payments
    ADD COLUMN provider_create_attempted_at TIMESTAMPTZ;

UPDATE payments
SET provider_create_attempted_at = COALESCE(updated_at, created_at)
WHERE provider_transaction_id IS NOT NULL;

DROP INDEX idx_payments_reconciliation_due;

CREATE INDEX idx_payments_reconciliation_due
    ON payments(reconciliation_next_at, id)
    WHERE status IN ('pending', 'closed')
      AND (provider_transaction_id IS NOT NULL OR provider_create_attempted_at IS NOT NULL)
      AND reconciliation_stopped_at IS NULL;

-- +goose Down
DROP INDEX idx_payments_reconciliation_due;

CREATE INDEX idx_payments_reconciliation_due
    ON payments(reconciliation_next_at, id)
    WHERE status IN ('pending', 'closed')
      AND provider_transaction_id IS NOT NULL
      AND reconciliation_stopped_at IS NULL;

ALTER TABLE payments
    DROP COLUMN provider_create_attempted_at;
