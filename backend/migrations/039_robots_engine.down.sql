-- Migration: 039_robots_engine (down)
DROP TABLE IF EXISTS robot_alerts;

DROP INDEX IF EXISTS idx_robot_executions_robot_started;
ALTER TABLE robot_executions DROP CONSTRAINT IF EXISTS robot_executions_trigger_check;
ALTER TABLE robot_executions DROP CONSTRAINT IF EXISTS robot_executions_status_check;
UPDATE robot_executions SET status = 'success' WHERE status IN ('ok', 'alert');
ALTER TABLE robot_executions ALTER COLUMN status SET DEFAULT 'pending';
ALTER TABLE robot_executions
    DROP COLUMN IF EXISTS duration_ms,
    DROP COLUMN IF EXISTS connections_checked,
    DROP COLUMN IF EXISTS critical_count,
    DROP COLUMN IF EXISTS warning_count,
    DROP COLUMN IF EXISTS info_count,
    DROP COLUMN IF EXISTS triggered_by,
    DROP COLUMN IF EXISTS trigger;

CREATE TABLE IF NOT EXISTS robot_schedules (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    robot_id VARCHAR(50) NOT NULL UNIQUE,
    cron_expression VARCHAR(50) NOT NULL,
    is_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS idx_robot_schedules_robot_id ON robot_schedules(robot_id);
CREATE INDEX IF NOT EXISTS idx_robot_schedules_is_enabled ON robot_schedules(is_enabled);
INSERT INTO robot_schedules (robot_id, cron_expression, is_enabled, updated_at)
SELECT robot_id, LEFT(cron_expression, 50), is_enabled, updated_at FROM robot_configs
ON CONFLICT (robot_id) DO NOTHING;

DROP TABLE IF EXISTS robot_configs;
