-- Replace external Chanshui with local, pinned candy/fingerprint evaluation.
-- Keep plan toggles, cadence, retained history and per-plan pause ownership.
-- In-flight external audits are no longer polled; no credentials are migrated.
-- Keep the previous configuration for an administrator-reviewed rollback.
CREATE TABLE IF NOT EXISTS scheduled_test_quality_legacy_backup (
    plan_id BIGINT PRIMARY KEY REFERENCES scheduled_test_plans(id) ON DELETE CASCADE,
    quality_provider VARCHAR(24) NOT NULL,
    quality_config JSONB NOT NULL,
    quality_audit_state JSONB NOT NULL,
    backed_up_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

INSERT INTO scheduled_test_quality_legacy_backup
    (plan_id, quality_provider, quality_config, quality_audit_state)
SELECT id, quality_provider, quality_config, quality_audit_state
FROM scheduled_test_plans WHERE quality_provider = 'chanshui'
ON CONFLICT (plan_id) DO NOTHING;

UPDATE scheduled_test_plans
SET quality_provider = 'codex_candy',
    quality_config = jsonb_build_object(
        'mode', CASE WHEN quality_check_enabled THEN 'both' ELSE 'candy' END,
        'effort', 'low',
        'expected_model', COALESCE(quality_config #>> '{stop_condition,expected_model}', '')
    ),
    quality_audit_state = '{}'::jsonb,
    updated_at = NOW()
WHERE quality_provider = 'chanshui';

ALTER TABLE scheduled_test_plans ALTER COLUMN quality_provider SET DEFAULT 'codex_candy';
