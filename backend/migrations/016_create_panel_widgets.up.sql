-- Migration: 016_create_panel_widgets
-- Creates panel_widgets table for widgets within user panels

CREATE TABLE IF NOT EXISTS panel_widgets (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    panel_id UUID NOT NULL REFERENCES user_panels(id) ON DELETE CASCADE,
    type VARCHAR(50) NOT NULL,
    title VARCHAR(100) NOT NULL,
    config JSONB DEFAULT '{}',
    widget_order INTEGER NOT NULL DEFAULT 0,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_panel_widgets_panel_id ON panel_widgets(panel_id);
CREATE INDEX IF NOT EXISTS idx_panel_widgets_panel_id_order ON panel_widgets(panel_id, widget_order);