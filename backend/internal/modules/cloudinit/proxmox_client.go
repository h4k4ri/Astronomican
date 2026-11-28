package cloudinit

import (
	"context"
	"fmt"
	"math"
	"net/url"
	"strings"

	backendproxmox "github.com/h4k4ri/astronomican/backend/internal/modules/proxmox"
	gp "github.com/luthermonson/go-proxmox"
)

type proxmoxClientBundle struct {
	client *backendproxmox.ProxmoxClient
}

func (s *Service) newProxmoxClient(ctx context.Context, connectionID string) (*proxmoxClientBundle, error) {
	conn, err := s.proxmoxRepo.GetByID(ctx, connectionID)
	if err != nil {
		return nil, fmt.Errorf("failed to get connection: %w", err)
	}
	if conn == nil {
		return nil, fmt.Errorf("connection not found")
	}

	if !conn.IsActive {
		return nil, fmt.Errorf("connection is inactive")
	}

	tokenSecret, err := s.proxmoxService.GetDecryptedTokenSecret(conn)
	if err != nil {
		return nil, fmt.Errorf("failed to decrypt token secret: %w", err)
	}

	client, err := backendproxmox.NewProxmoxClient(conn.APIURL, conn.TokenID, tokenSecret, conn.Fingerprint, 60)
	if err != nil {
		return nil, fmt.Errorf("failed to create proxmox client: %w", err)
	}

	return &proxmoxClientBundle{client: client}, nil
}

func (b *proxmoxClientBundle) nodeForName(ctx context.Context, nodeName string) (*gp.Node, error) {
	node, err := b.client.Client.Node(ctx, nodeName)
	if err != nil {
		return nil, fmt.Errorf("failed to get node %s: %w", nodeName, err)
	}

	if err := node.Status(ctx); err != nil {
		return nil, fmt.Errorf("failed to query node %s: %w", nodeName, err)
	}

	return node, nil
}

func (b *proxmoxClientBundle) getNextVMID(ctx context.Context) (int, error) {
	cluster, err := b.client.Client.Cluster(ctx)
	if err != nil {
		return 0, fmt.Errorf("failed to get cluster: %w", err)
	}
	return cluster.NextID(ctx)
}

// vmidInUse reports whether any guest in the cluster already uses the VMID.
func (b *proxmoxClientBundle) vmidInUse(ctx context.Context, vmid int) (bool, error) {
	cluster, err := b.client.Client.Cluster(ctx)
	if err != nil {
		return false, fmt.Errorf("failed to get cluster: %w", err)
	}
	resources, err := cluster.Resources(ctx, "vm")
	if err != nil {
		return false, fmt.Errorf("failed to list cluster guests: %w", err)
	}
	for _, resource := range resources {
		if resource.VMID == uint64(vmid) {
			return true, nil
		}
	}
	return false, nil
}

func (b *proxmoxClientBundle) validateTargetStorage(ctx context.Context, nodeName, storageName string) error {
	node, err := b.nodeForName(ctx, nodeName)
	if err != nil {
		return err
	}

	storages, err := node.Storages(ctx)
	if err != nil {
		return fmt.Errorf("failed to list storages for node %s: %w", nodeName, err)
	}

	for _, storage := range storages {
		if storage.Name != storageName {
			continue
		}
		if storage.Enabled != 1 || storage.Active != 1 {
			return fmt.Errorf("storage %s is not active", storageName)
		}
		if !strings.Contains(storage.Content, "images") && !strings.Contains(storage.Content, "rootdir") {
			return fmt.Errorf("storage %s does not support VM disks", storageName)
		}
		return nil
	}

	return fmt.Errorf("storage %s not found on node %s", storageName, nodeName)
}

func (b *proxmoxClientBundle) getStorageContentSize(ctx context.Context, nodeName, storageName, volID string) (uint64, error) {
	node, err := b.nodeForName(ctx, nodeName)
	if err != nil {
		return 0, err
	}

	storage, err := node.Storage(ctx, storageName)
	if err != nil {
		return 0, fmt.Errorf("failed to get storage %s: %w", storageName, err)
	}

	contents, err := storage.GetContent(ctx)
	if err != nil {
		return 0, fmt.Errorf("failed to get storage content for %s: %w", storageName, err)
	}

	for _, content := range contents {
		if content.Volid == volID {
			return content.Size, nil
		}
	}

	return 0, fmt.Errorf("volume %s not found in storage %s", volID, storageName)
}

func (b *proxmoxClientBundle) createEmptyVM(ctx context.Context, nodeName string, vmid int, name string, cpuCores, memoryMB int, bridge, resourcePool string) (*gp.Task, error) {
	node, err := b.nodeForName(ctx, nodeName)
	if err != nil {
		return nil, err
	}

	bridge = strings.TrimSpace(bridge)
	if bridge == "" {
		bridge = "vmbr0"
	}

	options := []gp.VirtualMachineOption{
		{Name: "name", Value: name},
		{Name: "cores", Value: cpuCores},
		{Name: "memory", Value: memoryMB},
		{Name: "ostype", Value: "l26"},
		{Name: "net0", Value: fmt.Sprintf("virtio,bridge=%s", bridge)},
		{Name: "scsihw", Value: "virtio-scsi-pci"},
		{Name: "serial0", Value: "socket"},
		{Name: "agent", Value: 1},
	}
	if strings.TrimSpace(resourcePool) != "" {
		options = append(options, gp.VirtualMachineOption{Name: "pool", Value: strings.TrimSpace(resourcePool)})
	}

	return node.NewVirtualMachine(ctx, vmid, options...)
}

func (b *proxmoxClientBundle) getVirtualMachine(ctx context.Context, nodeName string, vmid int) (*gp.VirtualMachine, error) {
	node, err := b.nodeForName(ctx, nodeName)
	if err != nil {
		return nil, err
	}

	return node.VirtualMachine(ctx, vmid)
}

func (b *proxmoxClientBundle) importDisk(ctx context.Context, nodeName string, vmid int, targetStorageID, sourceVolumeID string) (*gp.Task, error) {
	vm, err := b.getVirtualMachine(ctx, nodeName, vmid)
	if err != nil {
		return nil, err
	}

	return vm.Config(ctx, gp.VirtualMachineOption{
		Name:  "scsi0",
		Value: fmt.Sprintf("%s:0,import-from=%s", targetStorageID, sourceVolumeID),
	})
}

func (b *proxmoxClientBundle) resizeDisk(ctx context.Context, nodeName string, vmid int, disk string, sizeGB int) (*gp.Task, error) {
	vm, err := b.getVirtualMachine(ctx, nodeName, vmid)
	if err != nil {
		return nil, err
	}

	return vm.ResizeDisk(ctx, disk, fmt.Sprintf("%dG", sizeGB))
}

func (b *proxmoxClientBundle) startVM(ctx context.Context, nodeName string, vmid int) (*gp.Task, error) {
	vm, err := b.getVirtualMachine(ctx, nodeName, vmid)
	if err != nil {
		return nil, err
	}

	return vm.Start(ctx)
}

func (b *proxmoxClientBundle) stopVM(ctx context.Context, nodeName string, vmid int) (*gp.Task, error) {
	vm, err := b.getVirtualMachine(ctx, nodeName, vmid)
	if err != nil {
		return nil, err
	}

	return vm.Stop(ctx)
}

func (b *proxmoxClientBundle) deleteVM(ctx context.Context, nodeName string, vmid int) (*gp.Task, error) {
	vm, err := b.getVirtualMachine(ctx, nodeName, vmid)
	if err != nil {
		return nil, err
	}

	return vm.Delete(ctx)
}

func (b *proxmoxClientBundle) setCloudInitBootAndDisk(ctx context.Context, nodeName string, vmid int, targetStorageID, username, password, sshKeys, ipConfig string) (*gp.Task, error) {
	vm, err := b.getVirtualMachine(ctx, nodeName, vmid)
	if err != nil {
		return nil, err
	}

	options := []gp.VirtualMachineOption{
		{Name: "boot", Value: "order=scsi0"},
		{Name: "ide2", Value: fmt.Sprintf("%s:cloudinit", targetStorageID)},
		{Name: "ciuser", Value: username},
		{Name: "ipconfig0", Value: ipConfig},
	}
	if password != "" {
		options = append(options, gp.VirtualMachineOption{Name: "cipassword", Value: password})
	}
	if sshKeys != "" {
		encodedSSHKeys := strings.ReplaceAll(url.QueryEscape(sshKeys), "+", "%20")
		options = append(options, gp.VirtualMachineOption{Name: "sshkeys", Value: encodedSSHKeys})
	}
	return vm.Config(ctx, options...)
}

func ceilBytesToGiB(bytes uint64) int {
	return int(math.Ceil(float64(bytes) / float64(1024*1024*1024)))
}
