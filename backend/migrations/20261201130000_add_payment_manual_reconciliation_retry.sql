-- +goose Up
ALTER TABLE payments
    ADD COLUMN reconciliation_manual_retry BOOLEAN NOT NULL DEFAULT FALSE;

-- +goose Down
ALTER TABLE payments
    DROP COLUMN reconciliation_manual_retry;
