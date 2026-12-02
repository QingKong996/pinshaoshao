-- +goose Up
ALTER TABLE mock_payment_notifications ADD COLUMN claim_version BIGINT NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE mock_payment_notifications DROP COLUMN claim_version;
