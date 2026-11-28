-- Migration: 040_cloudinit_deployment_ownership (down)
DROP INDEX IF EXISTS idx_cloudinit_deployments_conn_node_vmid_live;
CREATE UNIQUE INDEX IF NOT EXISTS idx_cloudinit_deployments_node_vmid_unique ON cloudinit_deployments(node_name, vmid);
ALTER TABLE cloudinit_deployments DROP COLUMN IF EXISTS vm_created;
