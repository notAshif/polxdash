-- +goose Up
ALTER TABLE users ADD COLUMN polymarket_api_key VARCHAR(256);
ALTER TABLE users ADD COLUMN polymarket_api_secret VARCHAR(256);
ALTER TABLE users ADD COLUMN polymarket_api_passphrase VARCHAR(256);
ALTER TABLE users ALTER COLUMN cash_balance SET DEFAULT 10000.00;

-- +goose Down
ALTER TABLE users DROP COLUMN polymarket_api_key;
ALTER TABLE users DROP COLUMN polymarket_api_secret;
ALTER TABLE users DROP COLUMN polymarket_api_passphrase;
ALTER TABLE users ALTER COLUMN cash_balance DROP DEFAULT;
