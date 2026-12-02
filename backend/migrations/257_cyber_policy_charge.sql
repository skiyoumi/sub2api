-- cyber_policy fixed-fee penalty, surfaced in the risk-control audit log.

ALTER TABLE content_moderation_logs
    ADD COLUMN IF NOT EXISTS cyber_charge_amount NUMERIC(12, 4) NOT NULL DEFAULT 0;

ALTER TABLE content_moderation_logs
    ADD COLUMN IF NOT EXISTS cyber_charge_note TEXT NOT NULL DEFAULT '';

-- Idempotency and same-session dedupe ledger for the fixed cyber_policy fee.
-- request_id is the stable server request id, so a retried charge never deducts twice.
CREATE TABLE IF NOT EXISTS cyber_policy_charge_records (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id),
    api_key_id BIGINT NOT NULL DEFAULT 0,
    session_id VARCHAR(255) NOT NULL DEFAULT '',
    request_id VARCHAR(255) NOT NULL,
    requested_amount NUMERIC(20, 8) NOT NULL CHECK (requested_amount >= 0),
    charged_amount NUMERIC(20, 8) NOT NULL DEFAULT 0 CHECK (charged_amount >= 0),
    bonus_spent NUMERIC(20, 8) NOT NULL DEFAULT 0 CHECK (bonus_spent >= 0),
    permanent_spent NUMERIC(20, 8) NOT NULL DEFAULT 0 CHECK (permanent_spent >= 0),
    balance_after NUMERIC(20, 8) NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (request_id)
);

CREATE INDEX IF NOT EXISTS idx_cyber_policy_charge_records_session
    ON cyber_policy_charge_records (user_id, api_key_id, session_id, created_at DESC)
    WHERE session_id <> '' AND charged_amount > 0;
