-- +goose Up
ALTER TABLE mock_logistics_notifications ADD COLUMN claim_version BIGINT NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE mock_logistics_notifications DROP COLUMN claim_version;
