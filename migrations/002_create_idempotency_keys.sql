CREATE TABLE IF NOT EXISTS idempotency_keys (
    id           UUID         PRIMARY KEY DEFAULT gen_random_uuid(),
    key          VARCHAR(255) NOT NULL,
    payload_hash VARCHAR(64)  NOT NULL,
    response     JSONB,
    status       VARCHAR(20)  NOT NULL DEFAULT 'processing',
    created_at   TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    CONSTRAINT uq_idempotency_key UNIQUE (key)
);
