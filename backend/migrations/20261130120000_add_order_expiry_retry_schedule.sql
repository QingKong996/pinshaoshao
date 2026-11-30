-- +goose Up
ALTER TABLE orders
    ADD COLUMN expiry_attempts INTEGER NOT NULL DEFAULT 0 CHECK (expiry_attempts >= 0),
    ADD COLUMN expiry_next_attempt_at TIMESTAMPTZ;

-- +goose Down
ALTER TABLE orders
    DROP COLUMN expiry_next_attempt_at,
    DROP COLUMN expiry_attempts;
