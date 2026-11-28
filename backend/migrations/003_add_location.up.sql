-- Add location columns to proxmox_connections
ALTER TABLE proxmox_connections
ADD COLUMN IF NOT EXISTS latitude DOUBLE PRECISION,
ADD COLUMN IF NOT EXISTS longitude DOUBLE PRECISION,
ADD COLUMN IF NOT EXISTS location_name VARCHAR(255);

-- Create index for geospatial queries
CREATE INDEX IF NOT EXISTS idx_proxmox_connections_location ON proxmox_connections(latitude, longitude);
