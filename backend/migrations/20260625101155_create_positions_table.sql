-- +goose Up
CREATE TABLE positions (
    user_id UUID REFERENCES users(id) ON DELETE CASCADE,
    market_id VARCHAR(64) REFERENCES markets(id) ON DELETE CASCADE,
    outcome VARCHAR(4) CHECK (outcome IN ('YES', 'NO')) NOT NULL,
    shares INTEGER NOT NULL CHECK (shares > 0),
    avg_price DECIMAL(4, 2) NOT NULL, -- E.g., 0.62
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (user_id, market_id, outcome)
);

-- +goose Down
DROP TABLE positions