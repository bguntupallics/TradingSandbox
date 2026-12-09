-- V2: Add pending_orders table for queued order support

CREATE TABLE IF NOT EXISTS pending_orders (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id),
    symbol VARCHAR(10) NOT NULL,
    type VARCHAR(4) NOT NULL,
    quantity NUMERIC(19,2) NOT NULL,
    status VARCHAR(10) NOT NULL DEFAULT 'PENDING',
    reserved_amount NUMERIC(19,4),
    created_at TIMESTAMP NOT NULL,
    executed_at TIMESTAMP,
    executed_price NUMERIC(19,4),
    cancel_reason VARCHAR(255)
);

CREATE INDEX IF NOT EXISTS idx_pending_orders_user_status ON pending_orders(user_id, status);
