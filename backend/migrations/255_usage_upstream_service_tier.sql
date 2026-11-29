-- Keep the observed upstream tier separate from the customer's billing tier.
ALTER TABLE usage_logs
    ADD COLUMN IF NOT EXISTS upstream_service_tier VARCHAR(32);
