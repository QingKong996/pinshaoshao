-- +goose Up
ALTER TABLE mock_shipments ALTER COLUMN receiver_address TYPE VARCHAR(1000);

-- +goose Down
ALTER TABLE mock_shipments ALTER COLUMN receiver_address TYPE VARCHAR(500);
