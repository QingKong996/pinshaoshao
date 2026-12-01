-- +goose Up
CREATE TABLE shipment_dispatches (
    sub_order_id BIGINT PRIMARY KEY REFERENCES sub_orders(id),
    shop_id BIGINT NOT NULL,
    request JSONB NOT NULL,
    next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT (now() + INTERVAL '30 seconds')
);

CREATE INDEX shipment_dispatches_due_idx ON shipment_dispatches (next_attempt_at, sub_order_id);

-- +goose Down
DROP TABLE shipment_dispatches;
