-- Migration: 040_cloudinit_deployment_ownership (up)

-- vm_created records whether the VM at (node_name, vmid) was created by this
-- deployment. Start/stop/delete only touch Proxmox when it is TRUE, so a
-- deployment that failed because the VMID already belonged to another guest
-- can never act on that guest.
ALTER TABLE cloudinit_deployments
    ADD COLUMN IF NOT EXISTS vm_created BOOLEAN NOT NULL DEFAULT FALSE;

-- Backfill: deployments that got past VM creation own their VM. Rows in
-- 'error' are left FALSE on purpose: it is not known whether the failure
-- happened before or after the VM existed, and the safe side is to never
-- delete a VM that may belong to something else.
UPDATE cloudinit_deployments
SET vm_created = TRUE
WHERE status IN ('importing_disk', 'configuring', 'resizing', 'starting', 'running', 'stopping', 'stopped', 'deleting');

-- A VMID is only reserved by live deployments, and per connection: soft-deleted
-- rows must not block reuse, and two clusters may both have a node named "pve".
DROP INDEX IF EXISTS idx_cloudinit_deployments_node_vmid_unique;
CREATE UNIQUE INDEX IF NOT EXISTS idx_cloudinit_deployments_conn_node_vmid_live
    ON cloudinit_deployments(connection_id, node_name, vmid)
    WHERE status <> 'deleted';
