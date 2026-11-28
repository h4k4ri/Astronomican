package nodes

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/h4k4ri/astronomican/backend/internal/modules/proxmox"
	"github.com/h4k4ri/astronomican/backend/internal/shared/logger"
	"github.com/h4k4ri/astronomican/backend/internal/shared/security"
	gp "github.com/luthermonson/go-proxmox"
)

type Service struct {
	repo           *Repository
	proxmoxService *proxmox.Service
	proxmoxRepo    *proxmox.Repository
	encryption     *security.Encryption
	wsTickets      *wsTicketStore
}

func NewService(repo *Repository, proxmoxService *proxmox.Service, proxmoxRepo *proxmox.Repository, encryption *security.Encryption) *Service {
	return &Service{
		repo:           repo,
		proxmoxService: proxmoxService,
		proxmoxRepo:    proxmoxRepo,
		encryption:     encryption,
		wsTickets:      newWSTicketStore(),
	}
}

func (s *Service) GetAllNodes(ctx context.Context) ([]Node, error) {
	return s.repo.GetAll(ctx)
}

func (s *Service) GetNode(ctx context.Context, id string) (*Node, error) {
	node, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get node: %w", err)
	}
	if node == nil {
		return nil, errors.New("node not found")
	}
	return node, nil
}

func (s *Service) GetNodesByConnection(ctx context.Context, connID string) ([]Node, error) {
	return s.repo.GetByConnectionID(ctx, connID)
}

func (s *Service) GetNodeMetrics(ctx context.Context) ([]Node, error) {
	dbNodes, err := s.repo.GetAll(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get nodes: %w", err)
	}

	if len(dbNodes) == 0 {
		return dbNodes, nil
	}

	connections, err := s.proxmoxRepo.GetAll(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get connections: %w", err)
	}

	connByID := make(map[string]*proxmox.Connection, len(connections))
	for i := range connections {
		connByID[connections[i].ID] = &connections[i]
	}

	nodesByConn := make(map[string][]Node, len(connections))
	for _, n := range dbNodes {
		nodesByConn[n.ProxmoxConnectionID] = append(nodesByConn[n.ProxmoxConnectionID], n)
	}

	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		updates = make(map[string]Node, len(dbNodes))
	)

	// keepStored falls back to the stored values for a group. It takes the
	// mutex because goroutines from earlier iterations write to `updates` too.
	keepStored := func(group []Node) {
		mu.Lock()
		defer mu.Unlock()
		for _, n := range group {
			n.MetricsStale = true
			updates[n.ID] = n
		}
	}

	for connID, group := range nodesByConn {
		conn, ok := connByID[connID]
		if !ok {
			keepStored(group)
			continue
		}

		tokenSecret, err := s.proxmoxService.GetDecryptedTokenSecret(conn)
		if err != nil {
			logger.Warn("metrics: failed to decrypt token for connection %s: %v", connID, err)
			keepStored(group)
			continue
		}

		client, err := proxmox.NewProxmoxClient(
			conn.APIURL,
			conn.TokenID,
			tokenSecret,
			conn.Fingerprint,
			30,
		)
		if err != nil {
			logger.Warn("metrics: failed to create proxmox client for connection %s: %v", connID, err)
			keepStored(group)
			continue
		}

		for _, n := range group {
			wg.Add(1)
			go func(node Node) {
				defer wg.Done()
				status, err := client.GetNodeStatus(ctx, node.NodeName)
				if err != nil {
					logger.Warn("metrics: failed to get status for node %s: %v", node.NodeName, err)
					node.MetricsStale = true
					mu.Lock()
					updates[node.ID] = node
					mu.Unlock()
					return
				}

				updated := node
				if status.Status != "" {
					updated.Status = status.Status
				}
				updated.CPUUsage = float64(status.CPU)
				updated.MemoryTotal = int64(status.MemoryTotal)
				updated.MemoryUsed = int64(status.MemoryUsed)
				updated.DiskTotal = int64(status.DiskTotal)
				updated.DiskUsed = int64(status.DiskUsed)
				updated.UptimeSeconds = int64(status.Uptime)
				updated.PVEVersion = status.PVEVersion
				updated.LoadAvg = status.LoadAvg
				updated.IOWait = status.IOWait
				updated.SwapTotal = int64(status.SwapTotal)
				updated.SwapUsed = int64(status.SwapUsed)
				updated.LastSeenAt = time.Now()

				mu.Lock()
				updates[node.ID] = updated
				mu.Unlock()
			}(n)
		}
	}

	wg.Wait()

	result := make([]Node, 0, len(dbNodes))
	for _, n := range dbNodes {
		if u, ok := updates[n.ID]; ok {
			result = append(result, u)
		}
	}

	return result, nil
}

func buildSyncedNode(connID string, pn proxmox.NodeStatus, detailedStatus *proxmox.NodeStatus) *Node {
	node := &Node{
		ProxmoxConnectionID: connID,
		NodeName:            pn.NodeName,
		Status:              pn.Status,
		UptimeSeconds:       int64(pn.Uptime),
		LastSeenAt:          time.Now(),
	}

	if detailedStatus == nil {
		return node
	}

	if detailedStatus.Status != "" {
		node.Status = detailedStatus.Status
	}
	node.CPUUsage = float64(detailedStatus.CPU)
	node.MemoryTotal = int64(detailedStatus.MemoryTotal)
	node.MemoryUsed = int64(detailedStatus.MemoryUsed)
	node.DiskTotal = int64(detailedStatus.DiskTotal)
	node.DiskUsed = int64(detailedStatus.DiskUsed)
	node.UptimeSeconds = int64(detailedStatus.Uptime)
	node.PVEVersion = detailedStatus.PVEVersion

	return node
}

func (s *Service) SyncNodesFromProxmox(ctx context.Context, connID string) ([]Node, error) {
	conn, err := s.proxmoxRepo.GetByID(ctx, connID)
	if err != nil {
		return nil, fmt.Errorf("failed to get connection: %w", err)
	}
	if conn == nil {
		return nil, errors.New("connection not found")
	}

	tokenSecret, err := s.proxmoxService.GetDecryptedTokenSecret(conn)
	if err != nil {
		return nil, fmt.Errorf("failed to decrypt token secret: %w", err)
	}

	client, err := proxmox.NewProxmoxClient(
		conn.APIURL,
		conn.TokenID,
		tokenSecret,
		conn.Fingerprint,
		60,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create proxmox client: %w", err)
	}

	proxmoxNodes, err := client.GetNodes(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get nodes from proxmox: %w", err)
	}

	var syncedNodes []Node
	for _, pn := range proxmoxNodes {
		detailedStatus, err := client.GetNodeStatus(ctx, pn.NodeName)
		if err != nil {
			logger.Warn("failed to get detailed status for node %s: %v", pn.NodeName, err)
		}

		node := buildSyncedNode(connID, pn, detailedStatus)

		if err := s.repo.UpsertByNodeName(ctx, node); err != nil {
			logger.Warn("failed to upsert node %s: %v", pn.NodeName, err)
			continue
		}

		syncedNodes = append(syncedNodes, *node)
	}

	return syncedNodes, nil
}

func (s *Service) GetNodeDetails(ctx context.Context, nodeID string) (*proxmox.NodeDetailsResponse, error) {
	node, err := s.repo.GetByID(ctx, nodeID)
	if err != nil {
		return nil, fmt.Errorf("failed to get node: %w", err)
	}
	if node == nil {
		return nil, errors.New("node not found")
	}

	conn, err := s.proxmoxRepo.GetByID(ctx, node.ProxmoxConnectionID)
	if err != nil {
		return nil, fmt.Errorf("failed to get connection: %w", err)
	}
	if conn == nil {
		return nil, errors.New("connection not found")
	}

	tokenSecret, err := s.proxmoxService.GetDecryptedTokenSecret(conn)
	if err != nil {
		return nil, fmt.Errorf("failed to decrypt token secret: %w", err)
	}

	client, err := proxmox.NewProxmoxClient(
		conn.APIURL,
		conn.TokenID,
		tokenSecret,
		conn.Fingerprint,
		60,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create proxmox client: %w", err)
	}

	nodeStatus, err := client.GetNodeStatus(ctx, node.NodeName)
	if err != nil {
		return nil, fmt.Errorf("failed to get node status: %w", err)
	}

	response := &proxmox.NodeDetailsResponse{
		Node:     *nodeStatus,
		Syslog:   []string{},
		Disks:    []map[string]interface{}{},
		Network:  []map[string]interface{}{},
		Updates:  nil,
		Firewall: nil,
	}

	var (
		wg             sync.WaitGroup
		syslogResult   []string
		disksResult    []map[string]interface{}
		networkResult  []map[string]interface{}
		firewallResult []any
		syslogErr      error
		disksErr       error
		networkErr     error
		firewallErr    error
	)

	wg.Add(4)
	go func() {
		defer wg.Done()
		syslogResult, syslogErr = client.GetNodeSyslog(ctx, node.NodeName, 50)
	}()
	go func() {
		defer wg.Done()
		disksResult, disksErr = client.GetNodeDiskList(ctx, node.NodeName)
	}()
	go func() {
		defer wg.Done()
		networkResult, networkErr = client.GetNodeNetwork(ctx, node.NodeName)
	}()
	go func() {
		defer wg.Done()
		firewallResult, firewallErr = client.GetNodeFirewallConfig(ctx, node.NodeName)
	}()
	wg.Wait()

	if syslogErr == nil {
		response.Syslog = syslogResult
	}
	if disksErr == nil {
		response.Disks = disksResult
	}
	if networkErr == nil {
		response.Network = networkResult
	}
	if firewallErr == nil {
		response.Firewall = firewallResult
	}

	return response, nil
}

func (s *Service) createProxmoxClient(ctx context.Context, nodeID string) (*proxmox.ProxmoxClient, *Node, error) {
	node, err := s.repo.GetByID(ctx, nodeID)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to get node: %w", err)
	}
	if node == nil {
		return nil, nil, errors.New("node not found")
	}

	conn, err := s.proxmoxRepo.GetByID(ctx, node.ProxmoxConnectionID)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to get connection: %w", err)
	}
	if conn == nil {
		return nil, nil, errors.New("connection not found")
	}

	tokenSecret, err := s.proxmoxService.GetDecryptedTokenSecret(conn)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to decrypt token secret: %w", err)
	}

	client, err := proxmox.NewProxmoxClient(
		conn.APIURL,
		conn.TokenID,
		tokenSecret,
		conn.Fingerprint,
		60,
	)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to create proxmox client: %w", err)
	}

	return client, node, nil
}

func (s *Service) GetNodeServices(ctx context.Context, nodeID string) ([]map[string]any, error) {
	client, node, err := s.createProxmoxClient(ctx, nodeID)
	if err != nil {
		return nil, err
	}

	services, err := client.GetNodeServices(ctx, node.NodeName)
	if err != nil {
		return nil, fmt.Errorf("failed to get services: %w", err)
	}

	return services, nil
}

func (s *Service) GetNodeTasks(ctx context.Context, nodeID string) ([]map[string]any, error) {
	client, node, err := s.createProxmoxClient(ctx, nodeID)
	if err != nil {
		return nil, err
	}

	tasks, err := client.GetNodeTasks(ctx, node.NodeName)
	if err != nil {
		return nil, fmt.Errorf("failed to get tasks: %w", err)
	}

	return tasks, nil
}

func (s *Service) GetNodeTaskStatus(ctx context.Context, nodeID, upid string) (map[string]any, error) {
	client, node, err := s.createProxmoxClient(ctx, nodeID)
	if err != nil {
		return nil, err
	}

	status, err := client.GetNodeTaskStatus(ctx, node.NodeName, upid)
	if err != nil {
		return nil, fmt.Errorf("failed to get task status: %w", err)
	}

	return status, nil
}

func (s *Service) GetNodeDNS(ctx context.Context, nodeID string) (map[string]any, error) {
	client, node, err := s.createProxmoxClient(ctx, nodeID)
	if err != nil {
		return nil, err
	}

	dns, err := client.GetNodeDNS(ctx, node.NodeName)
	if err != nil {
		return nil, fmt.Errorf("failed to get dns: %w", err)
	}

	return dns, nil
}

func (s *Service) GetNodeTime(ctx context.Context, nodeID string) (map[string]any, error) {
	client, node, err := s.createProxmoxClient(ctx, nodeID)
	if err != nil {
		return nil, err
	}

	timeData, err := client.GetNodeTime(ctx, node.NodeName)
	if err != nil {
		return nil, fmt.Errorf("failed to get time: %w", err)
	}

	return timeData, nil
}

func (s *Service) GetNodeStorage(ctx context.Context, nodeID string) ([]map[string]any, error) {
	client, node, err := s.createProxmoxClient(ctx, nodeID)
	if err != nil {
		return nil, err
	}

	storage, err := client.GetNodeStorage(ctx, node.NodeName)
	if err != nil {
		return nil, fmt.Errorf("failed to get storage: %w", err)
	}

	return storage, nil
}

func (s *Service) GetNodeStorageContent(ctx context.Context, nodeID, storageName string) ([]map[string]any, error) {
	client, node, err := s.createProxmoxClient(ctx, nodeID)
	if err != nil {
		return nil, err
	}

	content, err := client.GetNodeStorageContent(ctx, node.NodeName, storageName)
	if err != nil {
		return nil, fmt.Errorf("failed to get storage content: %w", err)
	}

	return content, nil
}

func (s *Service) GetNodeDisks(ctx context.Context, nodeID string) ([]map[string]any, error) {
	client, node, err := s.createProxmoxClient(ctx, nodeID)
	if err != nil {
		return nil, err
	}

	disks, err := client.GetNodeDisks(ctx, node.NodeName)
	if err != nil {
		return nil, fmt.Errorf("failed to get disks: %w", err)
	}

	return disks, nil
}

func (s *Service) GetNodeRRDData(ctx context.Context, nodeID, timeframe, cf string) ([]map[string]any, error) {
	client, node, err := s.createProxmoxClient(ctx, nodeID)
	if err != nil {
		return nil, err
	}

	rrddata, err := client.GetNodeRRDData(ctx, node.NodeName, timeframe, cf)
	if err != nil {
		return nil, fmt.Errorf("failed to get rrddata: %w", err)
	}

	return rrddata, nil
}

func (s *Service) GetNodeNetwork(ctx context.Context, nodeID string) ([]map[string]any, error) {
	client, node, err := s.createProxmoxClient(ctx, nodeID)
	if err != nil {
		return nil, err
	}

	network, err := client.GetNodeNetwork(ctx, node.NodeName)
	if err != nil {
		return nil, fmt.Errorf("failed to get network: %w", err)
	}

	return network, nil
}

func (s *Service) GetNodeAptRepositories(ctx context.Context, nodeID string) ([]map[string]any, error) {
	client, node, err := s.createProxmoxClient(ctx, nodeID)
	if err != nil {
		return nil, err
	}

	repos, err := client.GetNodeAptRepositories(ctx, node.NodeName)
	if err != nil {
		return nil, fmt.Errorf("failed to get apt repositories: %w", err)
	}

	return repos, nil
}

func (s *Service) GetNodeAptVersions(ctx context.Context, nodeID string) ([]map[string]any, error) {
	client, node, err := s.createProxmoxClient(ctx, nodeID)
	if err != nil {
		return nil, err
	}

	versions, err := client.GetNodeAptVersions(ctx, node.NodeName)
	if err != nil {
		return nil, fmt.Errorf("failed to get apt versions: %w", err)
	}

	return versions, nil
}

func (s *Service) GetNodeAptChangelog(ctx context.Context, nodeID, packageName string) (string, error) {
	client, node, err := s.createProxmoxClient(ctx, nodeID)
	if err != nil {
		return "", err
	}

	changelog, err := client.GetNodeAptChangelog(ctx, node.NodeName, packageName)
	if err != nil {
		return "", fmt.Errorf("failed to get apt changelog: %w", err)
	}

	return changelog, nil
}

func (s *Service) GetNodeHardwarePCI(ctx context.Context, nodeID string) ([]map[string]any, error) {
	client, node, err := s.createProxmoxClient(ctx, nodeID)
	if err != nil {
		return nil, err
	}

	devices, err := client.GetNodeHardwarePCI(ctx, node.NodeName)
	if err != nil {
		return nil, fmt.Errorf("failed to get pci devices: %w", err)
	}

	return devices, nil
}

func (s *Service) GetNodeHardwareUSB(ctx context.Context, nodeID string) ([]map[string]any, error) {
	client, node, err := s.createProxmoxClient(ctx, nodeID)
	if err != nil {
		return nil, err
	}

	devices, err := client.GetNodeHardwareUSB(ctx, node.NodeName)
	if err != nil {
		return nil, fmt.Errorf("failed to get usb devices: %w", err)
	}

	return devices, nil
}

func (s *Service) GetNodeScanNFS(ctx context.Context, nodeID string) ([]map[string]any, error) {
	client, node, err := s.createProxmoxClient(ctx, nodeID)
	if err != nil {
		return nil, err
	}

	items, err := client.GetNodeScanNFS(ctx, node.NodeName)
	if err != nil {
		return nil, fmt.Errorf("failed to scan nfs: %w", err)
	}

	return items, nil
}

func (s *Service) GetNodeScanLVM(ctx context.Context, nodeID string) ([]map[string]any, error) {
	client, node, err := s.createProxmoxClient(ctx, nodeID)
	if err != nil {
		return nil, err
	}

	items, err := client.GetNodeScanLVM(ctx, node.NodeName)
	if err != nil {
		return nil, fmt.Errorf("failed to scan lvm: %w", err)
	}

	return items, nil
}

func (s *Service) GetNodeScanISCSI(ctx context.Context, nodeID string) ([]map[string]any, error) {
	client, node, err := s.createProxmoxClient(ctx, nodeID)
	if err != nil {
		return nil, err
	}

	items, err := client.GetNodeScanISCSI(ctx, node.NodeName)
	if err != nil {
		return nil, fmt.Errorf("failed to scan iscsi: %w", err)
	}

	return items, nil
}

func (s *Service) GetNodeScanZFS(ctx context.Context, nodeID string) ([]map[string]any, error) {
	client, node, err := s.createProxmoxClient(ctx, nodeID)
	if err != nil {
		return nil, err
	}

	items, err := client.GetNodeScanZFS(ctx, node.NodeName)
	if err != nil {
		return nil, fmt.Errorf("failed to scan zfs: %w", err)
	}

	return items, nil
}

func (s *Service) GetNodeJournal(ctx context.Context, nodeID string, lines int) ([]map[string]any, error) {
	client, node, err := s.createProxmoxClient(ctx, nodeID)
	if err != nil {
		return nil, err
	}

	entries, err := client.GetNodeJournal(ctx, node.NodeName, lines)
	if err != nil {
		return nil, fmt.Errorf("failed to get journal: %w", err)
	}

	return entries, nil
}

func (s *Service) GetNodeNetstat(ctx context.Context, nodeID string) ([]map[string]any, error) {
	client, node, err := s.createProxmoxClient(ctx, nodeID)
	if err != nil {
		return nil, err
	}

	entries, err := client.GetNodeNetstat(ctx, node.NodeName)
	if err != nil {
		return nil, fmt.Errorf("failed to get netstat: %w", err)
	}

	return entries, nil
}

func (s *Service) GetNodeFirewallRules(ctx context.Context, nodeID string) ([]map[string]any, error) {
	client, node, err := s.createProxmoxClient(ctx, nodeID)
	if err != nil {
		return nil, err
	}

	rules, err := client.GetNodeFirewallRules(ctx, node.NodeName)
	if err != nil {
		return nil, fmt.Errorf("failed to get firewall rules: %w", err)
	}

	return rules, nil
}

func (s *Service) GetNodeFirewallOptions(ctx context.Context, nodeID string) (map[string]any, error) {
	client, node, err := s.createProxmoxClient(ctx, nodeID)
	if err != nil {
		return nil, err
	}

	options, err := client.GetNodeFirewallOptions(ctx, node.NodeName)
	if err != nil {
		return nil, fmt.Errorf("failed to get firewall options: %w", err)
	}

	return options, nil
}

func (s *Service) GetNodeFirewallLog(ctx context.Context, nodeID string) ([]map[string]any, error) {
	client, node, err := s.createProxmoxClient(ctx, nodeID)
	if err != nil {
		return nil, err
	}

	logs, err := client.GetNodeFirewallLog(ctx, node.NodeName)
	if err != nil {
		return nil, fmt.Errorf("failed to get firewall log: %w", err)
	}

	return logs, nil
}

func (s *Service) GetNodeSyslog(ctx context.Context, nodeID string, lines int) ([]string, error) {
	client, node, err := s.createProxmoxClient(ctx, nodeID)
	if err != nil {
		return nil, err
	}

	logs, err := client.GetNodeSyslog(ctx, node.NodeName, lines)
	if err != nil {
		return nil, fmt.Errorf("failed to get syslog: %w", err)
	}

	return logs, nil
}

func (s *Service) GetNodeQemu(ctx context.Context, nodeID string) ([]map[string]any, error) {
	client, node, err := s.createProxmoxClient(ctx, nodeID)
	if err != nil {
		return nil, err
	}

	vms, err := client.GetNodeQemu(ctx, node.NodeName)
	if err != nil {
		return nil, fmt.Errorf("failed to get qemu VMs: %w", err)
	}

	return vms, nil
}

func (s *Service) GetNodeLXC(ctx context.Context, nodeID string) ([]map[string]any, error) {
	client, node, err := s.createProxmoxClient(ctx, nodeID)
	if err != nil {
		return nil, err
	}

	containers, err := client.GetNodeLXC(ctx, node.NodeName)
	if err != nil {
		return nil, fmt.Errorf("failed to get lxc containers: %w", err)
	}

	return containers, nil
}

func (s *Service) GetVMConfig(ctx context.Context, nodeID string, vmid int) (map[string]any, error) {
	client, node, err := s.createProxmoxClient(ctx, nodeID)
	if err != nil {
		return nil, err
	}

	config, err := client.GetVMConfig(ctx, node.NodeName, vmid)
	if err != nil {
		return nil, fmt.Errorf("failed to get VM config: %w", err)
	}

	return config, nil
}

func (s *Service) GetSSHAccess(ctx context.Context, nodeID string) (*SSHAccess, error) {
	node, err := s.repo.GetByID(ctx, nodeID)
	if err != nil {
		return nil, fmt.Errorf("failed to get node: %w", err)
	}
	if node == nil {
		return nil, errors.New("node not found")
	}

	access, err := s.repo.GetSSHAccessByNodeID(ctx, nodeID)
	if err != nil {
		return nil, err
	}
	if access == nil {
		return &SSHAccess{
			NodeID: nodeID,
			Port:   22,
		}, nil
	}

	return access, nil
}

func (s *Service) SaveSSHAccess(ctx context.Context, nodeID string, req *UpdateSSHAccessRequest) (*SSHAccess, error) {
	node, err := s.repo.GetByID(ctx, nodeID)
	if err != nil {
		return nil, fmt.Errorf("failed to get node: %w", err)
	}
	if node == nil {
		return nil, errors.New("node not found")
	}

	access, err := s.repo.GetSSHAccessByNodeID(ctx, nodeID)
	if err != nil {
		return nil, err
	}
	if access == nil {
		access = &SSHAccess{
			NodeID: nodeID,
		}
	}

	authType := strings.ToLower(strings.TrimSpace(req.AuthType))
	if authType != "password" && authType != "key" {
		return nil, errors.New("auth_type must be password or key")
	}

	port := req.Port
	if port <= 0 {
		port = 22
	}

	// A different endpoint is a different server: its key must be learned anew.
	endpointChanged := access.Host != "" && (access.Host != strings.TrimSpace(req.Host) || access.Port != port)

	access.NodeID = nodeID
	access.Host = strings.TrimSpace(req.Host)
	access.Port = port
	access.Username = strings.TrimSpace(req.Username)
	access.AuthType = authType

	if access.Host == "" {
		return nil, errors.New("host is required")
	}
	if access.Username == "" {
		return nil, errors.New("username is required")
	}

	switch authType {
	case "password":
		if req.Password != "" {
			encrypted, err := s.encryption.Encrypt(req.Password)
			if err != nil {
				return nil, fmt.Errorf("failed to encrypt password: %w", err)
			}
			access.PasswordEncrypted = encrypted
		} else if access.PasswordEncrypted == "" {
			return nil, errors.New("password is required for password auth")
		}
		access.PrivateKeyEncrypted = ""
		access.PassphraseEncrypted = ""
	case "key":
		if req.PrivateKey != "" {
			encrypted, err := s.encryption.Encrypt(req.PrivateKey)
			if err != nil {
				return nil, fmt.Errorf("failed to encrypt private key: %w", err)
			}
			access.PrivateKeyEncrypted = encrypted
		} else if access.PrivateKeyEncrypted == "" {
			return nil, errors.New("private_key is required for key auth")
		}

		if req.Passphrase != "" {
			encrypted, err := s.encryption.Encrypt(req.Passphrase)
			if err != nil {
				return nil, fmt.Errorf("failed to encrypt passphrase: %w", err)
			}
			access.PassphraseEncrypted = encrypted
		}
		access.PasswordEncrypted = ""
	}

	if err := s.repo.UpsertSSHAccess(ctx, access); err != nil {
		return nil, err
	}
	if endpointChanged {
		if err := s.repo.ClearSSHHostKey(ctx, nodeID); err != nil {
			return nil, err
		}
	}

	return s.repo.GetSSHAccessByNodeID(ctx, nodeID)
}

// ForgetSSHHostKey drops the pinned host key so the next connection pins the
// key the server presents (after a legitimate reinstall or key rotation).
func (s *Service) ForgetSSHHostKey(ctx context.Context, nodeID string) error {
	access, err := s.repo.GetSSHAccessByNodeID(ctx, nodeID)
	if err != nil {
		return err
	}
	if access == nil {
		return errors.New("ssh access not found")
	}
	return s.repo.ClearSSHHostKey(ctx, nodeID)
}

func (s *Service) DeleteSSHAccess(ctx context.Context, nodeID string) error {
	node, err := s.repo.GetByID(ctx, nodeID)
	if err != nil {
		return fmt.Errorf("failed to get node: %w", err)
	}
	if node == nil {
		return errors.New("node not found")
	}

	return s.repo.DeleteSSHAccess(ctx, nodeID)
}

func (s *Service) CreateVMConsoleSession(ctx context.Context, nodeID string, vmid int, userID string) (*VMConsoleSession, error) {
	client, node, err := s.createProxmoxClient(ctx, nodeID)
	if err != nil {
		return nil, err
	}

	pveNode, err := client.Client.Node(ctx, node.NodeName)
	if err != nil {
		return nil, fmt.Errorf("failed to get node: %w", err)
	}

	vm, err := pveNode.VirtualMachine(ctx, vmid)
	if err != nil {
		return nil, fmt.Errorf("failed to get VM: %w", err)
	}

	vnc, err := vm.VNCProxy(ctx, &gp.VNCConfig{GeneratePassword: true, Websocket: true})
	if err != nil {
		return nil, fmt.Errorf("failed to create VNC proxy: %w", err)
	}
	if vnc.Port == 0 || vnc.Ticket == "" {
		return nil, errors.New("VNC proxy did not return connection details")
	}

	// The VNC ticket and password stay server-side, keyed by a one-time ticket.
	ticket, expiresAt, err := s.wsTickets.issue(wsTicket{
		kind:        wsTicketVMConsole,
		userID:      userID,
		nodeID:      nodeID,
		vmid:        vmid,
		vncPort:     int(vnc.Port),
		vncTicket:   vnc.Ticket,
		vncUser:     vnc.User,
		vncPassword: vnc.Password,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to issue console ticket: %w", err)
	}

	return &VMConsoleSession{
		WebSocketPath: fmt.Sprintf("/api/v1/nodes/%s/qemu/%d/vnc-websocket", nodeID, vmid),
		Ticket:        ticket,
		ExpiresAt:     expiresAt,
		Username:      vnc.User,
		Password:      vnc.Password,
	}, nil
}
