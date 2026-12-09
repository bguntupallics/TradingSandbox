-- V3: Add watchlist_items table

CREATE TABLE IF NOT EXISTS watchlist_items (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id),
    symbol VARCHAR(10) NOT NULL,
    added_at TIMESTAMP NOT NULL,
    UNIQUE(user_id, symbol)
);
