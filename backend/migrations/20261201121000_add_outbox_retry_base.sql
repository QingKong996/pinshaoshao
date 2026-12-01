-- +goose Up
ALTER TABLE outbox_events
    ADD COLUMN retry_base INTEGER NOT NULL DEFAULT 0
        CHECK (retry_base >= 0 AND retry_base <= attempts);

-- +goose Down
ALTER TABLE outbox_events DROP COLUMN retry_base;
