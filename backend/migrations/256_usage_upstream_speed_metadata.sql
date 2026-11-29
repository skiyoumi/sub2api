-- Provider speed declarations are separate from body observations and billing.
ALTER TABLE usage_logs ADD COLUMN IF NOT EXISTS upstream_speed_metadata JSONB;
COMMENT ON COLUMN usage_logs.upstream_speed_metadata IS
    'Provider-declared speed, billing and multiplier, provenance, validation and local application snapshot; not a reconciled provider invoice';
