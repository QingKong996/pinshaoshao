-- +goose Up
ALTER TABLE shipment_dispatches
    ADD COLUMN attempts INTEGER NOT NULL DEFAULT 0 CHECK (attempts >= 0),
    ADD COLUMN retry_base INTEGER NOT NULL DEFAULT 0 CHECK (retry_base >= 0 AND retry_base <= attempts),
    ADD COLUMN last_error TEXT,
    ADD COLUMN stopped_at TIMESTAMPTZ;

DROP INDEX shipment_dispatches_due_idx;
CREATE INDEX shipment_dispatches_due_idx ON shipment_dispatches (next_attempt_at, sub_order_id)
    WHERE stopped_at IS NULL;

ALTER TABLE shipments ADD COLUMN reconciliation_next_at TIMESTAMPTZ DEFAULT (now() + INTERVAL '1 minute');
CREATE INDEX shipments_reconciliation_due_idx ON shipments (reconciliation_next_at, id)
    WHERE reconciliation_next_at IS NOT NULL;

-- +goose Down
DROP INDEX shipments_reconciliation_due_idx;
ALTER TABLE shipments DROP COLUMN reconciliation_next_at;

DROP INDEX shipment_dispatches_due_idx;
ALTER TABLE shipment_dispatches DROP COLUMN stopped_at, DROP COLUMN last_error, DROP COLUMN retry_base, DROP COLUMN attempts;
CREATE INDEX shipment_dispatches_due_idx ON shipment_dispatches (next_attempt_at, sub_order_id);
