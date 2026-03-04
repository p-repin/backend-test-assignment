CREATE TABLE IF NOT EXISTS users (
    id         UUID        PRIMARY KEY DEFAULT gen_random_uuid(),
    balance    NUMERIC(20, 8) NOT NULL DEFAULT 0 CHECK (balance >= 0),
    currency   VARCHAR(10) NOT NULL DEFAULT 'USDT',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Seed a test user for development/testing
INSERT INTO users (id, balance, currency)
VALUES ('00000000-0000-0000-0000-000000000001', 10000.00000000, 'USDT')
ON CONFLICT DO NOTHING;
