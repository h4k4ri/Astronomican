-- Migration: 039_robots_engine
-- Health-monitoring engine for the built-in robots: per-robot config,
-- richer executions (trigger, alert counts, report) and alert dedup state.

-- 1. Configuration, one row per built-in robot. A missing row means "use the
--    robot's defaults". Replaces robot_schedules.
CREATE TABLE IF NOT EXISTS robot_configs (
    robot_id VARCHAR(50) PRIMARY KEY,
    is_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    cron_expression VARCHAR(100) NOT NULL,
    thresholds JSONB NOT NULL DEFAULT '{}'::jsonb,
    target_connection_ids UUID[] NOT NULL DEFAULT '{}',
    notify_integration_id UUID NULL REFERENCES integrations(id) ON DELETE SET NULL,
    notify_min_severity VARCHAR(16) NOT NULL DEFAULT 'warning'
        CHECK (notify_min_severity IN ('warning', 'critical')),
    notify_in_app BOOLEAN NOT NULL DEFAULT FALSE,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_by UUID NULL REFERENCES users(id) ON DELETE SET NULL
);

-- The old single robot "health-check" became "saude-nos".
INSERT INTO robot_configs (robot_id, is_enabled, cron_expression, updated_at)
SELECT CASE WHEN robot_id = 'health-check' THEN 'saude-nos' ELSE robot_id END,
       is_enabled, cron_expression, COALESCE(updated_at, NOW())
FROM robot_schedules
ON CONFLICT (robot_id) DO NOTHING;

DROP TABLE IF EXISTS robot_schedules;

-- 2. Executions: trigger, who ran it, alert counts, duration.
ALTER TABLE robot_executions
    ADD COLUMN IF NOT EXISTS trigger VARCHAR(16) NOT NULL DEFAULT 'manual',
    ADD COLUMN IF NOT EXISTS triggered_by UUID NULL REFERENCES users(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS info_count INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS warning_count INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS critical_count INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS connections_checked INTEGER NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS duration_ms INTEGER NULL;

-- Old health-check reports: alerts[] with severity warning|error.
UPDATE robot_executions SET
    warning_count = COALESCE((SELECT count(*) FROM jsonb_array_elements(result->'alerts') a WHERE a->>'severity' = 'warning'), 0),
    critical_count = COALESCE((SELECT count(*) FROM jsonb_array_elements(result->'alerts') a WHERE a->>'severity' = 'error'), 0)
WHERE result IS NOT NULL AND jsonb_typeof(result->'alerts') = 'array';

UPDATE robot_executions SET status = CASE
    WHEN status = 'success' AND warning_count + critical_count > 0 THEN 'alert'
    WHEN status = 'success' THEN 'ok'
    WHEN status IN ('running', 'ok', 'alert', 'failed') THEN status
    ELSE 'failed' END;
-- Anything still "running" from before this engine can never finish.
UPDATE robot_executions SET status = 'failed', error_message = COALESCE(error_message, 'interrompida')
WHERE status = 'running';

ALTER TABLE robot_executions DROP CONSTRAINT IF EXISTS robot_executions_status_check;
ALTER TABLE robot_executions ADD CONSTRAINT robot_executions_status_check
    CHECK (status IN ('running', 'ok', 'alert', 'failed'));
ALTER TABLE robot_executions DROP CONSTRAINT IF EXISTS robot_executions_trigger_check;
ALTER TABLE robot_executions ADD CONSTRAINT robot_executions_trigger_check
    CHECK (trigger IN ('manual', 'schedule'));
ALTER TABLE robot_executions ALTER COLUMN status SET DEFAULT 'running';

CREATE INDEX IF NOT EXISTS idx_robot_executions_robot_started ON robot_executions(robot_id, started_at DESC);

-- 3. Alert dedup: one row per (robot, problem). Open alerts are re-notified
--    after a quiet period; a resolved one sends a "resolvido" message.
CREATE TABLE IF NOT EXISTS robot_alerts (
    robot_id VARCHAR(50) NOT NULL,
    fingerprint VARCHAR(64) NOT NULL,
    connection_id UUID NULL REFERENCES proxmox_connections(id) ON DELETE CASCADE,
    connection_name VARCHAR(120) NULL,
    node VARCHAR(120) NULL,
    resource TEXT NULL,
    check_name VARCHAR(64) NOT NULL,
    severity VARCHAR(16) NOT NULL CHECK (severity IN ('warning', 'critical')),
    message TEXT NOT NULL,
    first_seen_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_seen_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_notified_at TIMESTAMPTZ NULL,
    resolved BOOLEAN NOT NULL DEFAULT FALSE,
    resolved_at TIMESTAMPTZ NULL,
    PRIMARY KEY (robot_id, fingerprint)
);
CREATE INDEX IF NOT EXISTS idx_robot_alerts_open ON robot_alerts(robot_id) WHERE NOT resolved;
