CREATE TABLE IF NOT EXISTS withdrawals (
    id                 UUID           PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id            UUID           NOT NULL REFERENCES users(id),
    amount             NUMERIC(20, 8) NOT NULL CHECK (amount > 0),
    currency           VARCHAR(10)    NOT NULL,
    destination        TEXT           NOT NULL,
    status             VARCHAR(20)    NOT NULL DEFAULT 'pending',
    idempotency_key_id UUID           NOT NULL REFERENCES idempotency_keys(id),
    created_at         TIMESTAMPTZ    NOT NULL DEFAULT NOW(),
    updated_at         TIMESTAMPTZ    NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_withdrawals_user_id         ON withdrawals(user_id);
CREATE INDEX IF NOT EXISTS idx_withdrawals_idempotency_key ON withdrawals(idempotency_key_id);
