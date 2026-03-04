CREATE TABLE IF NOT EXISTS ledger_entries (
    id            UUID           PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id       UUID           NOT NULL REFERENCES users(id),
    withdrawal_id UUID           NOT NULL REFERENCES withdrawals(id),
    amount        NUMERIC(20, 8) NOT NULL,
    type          VARCHAR(20)    NOT NULL,
    created_at    TIMESTAMPTZ    NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_ledger_entries_user_id ON ledger_entries(user_id);
