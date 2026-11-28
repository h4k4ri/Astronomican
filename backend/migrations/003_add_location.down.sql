-- Remove location columns from proxmox_connections
ALTER TABLE proxmox_connections
DROP COLUMN IF EXISTS latitude,
DROP COLUMN IF EXISTS longitude,
DROP COLUMN IF EXISTS location_name;

-- Drop geospatial index
DROP INDEX IF EXISTS idx_proxmox_connections_location;
