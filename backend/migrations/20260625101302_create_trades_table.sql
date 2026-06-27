-- +goose Up
CREATE TABLE trades (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id UUID REFERENCES users(id) ON DELETE CASCADE,
    market_id VARCHAR(64) REFERENCES markets(id) ON DELETE CASCADE,
    trade_type VARCHAR(4) CHECK (trade_type IN ('BUY', 'SELL')) NOT NULL,
    outcome VARCHAR(4) CHECK (outcome IN ('YES', 'NO')) NOT NULL,
    shares INTEGER NOT NULL,
    price DECIMAL(4, 2) NOT NULL,
    total_cost DECIMAL(12, 2) NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

-- +goose Down
DROP TABLE trades
