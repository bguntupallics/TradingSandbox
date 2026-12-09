-- V5: Add portfolio_snapshots table

CREATE TABLE IF NOT EXISTS portfolio_snapshots (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id),
    snapshot_date DATE NOT NULL,
    total_value NUMERIC(19,4) NOT NULL,
    cash_balance NUMERIC(19,4) NOT NULL,
    holdings_value NUMERIC(19,4) NOT NULL,
    UNIQUE(user_id, snapshot_date)
);
