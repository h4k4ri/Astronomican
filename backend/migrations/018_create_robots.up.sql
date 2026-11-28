-- Migration: 018_create_robots
-- Creates tables for robot executions and schedules

CREATE TABLE IF NOT EXISTS robot_executions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    robot_id VARCHAR(50) NOT NULL,
    connection_id UUID REFERENCES proxmox_connections(id) ON DELETE SET NULL,
    node_name VARCHAR(120),
    status VARCHAR(20) NOT NULL DEFAULT 'pending',
    started_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    finished_at TIMESTAMP WITH TIME ZONE,
    result JSONB,
    error_message TEXT
);

CREATE INDEX IF NOT EXISTS idx_robot_executions_robot_id ON robot_executions(robot_id);
CREATE INDEX IF NOT EXISTS idx_robot_executions_started_at ON robot_executions(started_at);
CREATE INDEX IF NOT EXISTS idx_robot_executions_status ON robot_executions(status);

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
