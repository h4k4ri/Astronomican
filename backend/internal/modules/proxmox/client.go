package proxmox

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/h4k4ri/astronomican/backend/internal/shared/security"
	"github.com/luthermonson/go-proxmox"
)

type ProxmoxClient struct {
	Client *proxmox.Client
}

type NodeStatus struct {
	NodeName    string  `json:"node_name"`
	Status      string  `json:"status"`
	CPU         float64 `json:"cpu"`
	MaxCPU      uint64  `json:"max_cpu"`
	MemoryTotal uint64  `json:"max_mem"`
	MemoryUsed  uint64  `json:"mem"`
	DiskTotal   uint64  `json:"max_disk"`
	DiskUsed    uint64  `json:"disk"`
	Uptime      uint64  `json:"uptime"`
	PVEVersion  string  `json:"pve_version"`
	Online      int     `json:"online"`
	IP          string  `json:"ip"`
	// Extra live fields from /nodes/{node}/status.
	LoadAvg    []string `json:"loadavg,omitempty"`
	IOWait     float64  `json:"wait"`
	SwapTotal  uint64   `json:"swap_total"`
	SwapUsed   uint64   `json:"swap_used"`
	KSMShared  uint64   `json:"ksm_shared"`
	CPUModel   string   `json:"cpu_model,omitempty"`
	CPUSockets uint64   `json:"cpu_sockets,omitempty"`
	CPUCores   uint64   `json:"cpu_cores,omitempty"`
	CPUMHz     string   `json:"cpu_mhz,omitempty"`
	Kernel     string   `json:"kernel,omitempty"`
}

func NewProxmoxClient(apiURL, tokenID, tokenSecret, fingerprint string, timeoutSeconds int) (*ProxmoxClient, error) {
	baseURL := normalizeAPIURL(apiURL)

	serverName := ""
	if u, err := url.Parse(baseURL); err == nil {
		serverName = u.Hostname()
	}
	// TLS to Proxmox is always authenticated: the SHA-256 fingerprint pins
	// PVE's self-signed certificate, otherwise the chain must be CA-trusted.
	tlsConfig := security.PVETLSConfig(serverName, fingerprint)

	httpClient := &http.Client{
		// Must stay a plain *http.Transport: go-proxmox's VNC/terminal
		// WebSocket dialers type-assert it to reuse TLSClientConfig.
		Transport: &http.Transport{
			TLSClientConfig: tlsConfig,
		},
		Timeout: time.Duration(timeoutSeconds) * time.Second,
	}

	client := proxmox.NewClient(baseURL,
		proxmox.WithHTTPClient(httpClient),
		proxmox.WithAPIToken(tokenID, tokenSecret),
	)

	return &ProxmoxClient{
		Client: client,
	}, nil
}

func normalizeAPIURL(apiURL string) string {
	baseURL := strings.TrimSuffix(apiURL, "/")
	if strings.HasSuffix(baseURL, "/api2/json") {
		return baseURL
	}
	return baseURL + "/api2/json"
}

func (c *ProxmoxClient) TestConnection(ctx context.Context) error {
	version, err := c.Client.Version(ctx)
	if err != nil {
		return fmt.Errorf("connection failed: %w", security.ExplainPVETLSError(err))
	}

	if version.Release == "" && version.Version == "" {
		return fmt.Errorf("no version info returned")
	}

	return nil
}

func (c *ProxmoxClient) GetNodes(ctx context.Context) ([]NodeStatus, error) {
	nodes, err := c.Client.Nodes(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get nodes: %w", security.ExplainPVETLSError(err))
	}

	result := make([]NodeStatus, 0)
	for _, n := range nodes {
		result = append(result, NodeStatus{
			NodeName: n.Node,
			Status:   n.Status,
			Uptime:   n.Uptime,
		})
	}

	return result, nil
}

func (c *ProxmoxClient) GetNodeStatus(ctx context.Context, nodeName string) (*NodeStatus, error) {
	var rawResult any
	err := c.Client.Get(ctx, "/nodes/"+nodeName+"/status", &rawResult)
	if err != nil {
		return nil, fmt.Errorf("failed to get node status: %w", err)
	}

	var statusResult map[string]any
	switch v := rawResult.(type) {
	case map[string]any:
		statusResult = v
	case []any:
		if len(v) > 0 {
			if m, ok := v[0].(map[string]any); ok {
				statusResult = m
			}
		}
	}

	if statusResult == nil {
		return nil, fmt.Errorf("unexpected status response format")
	}

	payload := statusResult
	if data, ok := statusResult["data"].(map[string]any); ok {
		payload = data
	}

	memory := getNestedMap(payload, "memory")
	rootfs := getNestedMap(payload, "rootfs")
	cpuinfo := getNestedMap(payload, "cpuinfo")
	swap := getNestedMap(payload, "swap")
	ksm := getNestedMap(payload, "ksm")

	nodeStatus := NodeStatus{
		NodeName:    nodeName,
		Status:      getString(payload, "status"),
		CPU:         getFloat64(payload, "cpu"),
		MaxCPU:      getUint64(cpuinfo, "cpus"),
		MemoryTotal: getNestedUint64(memory, "total"),
		MemoryUsed:  getNestedUint64(memory, "used"),
		DiskTotal:   getNestedUint64(rootfs, "total"),
		DiskUsed:    getNestedUint64(rootfs, "used"),
		Uptime:      getUint64(payload, "uptime"),
		PVEVersion:  getString(payload, "pveversion"),
		LoadAvg:     getStringSlice(payload, "loadavg"),
		IOWait:      getFloat64(payload, "wait"),
		SwapTotal:   getNestedUint64(swap, "total"),
		SwapUsed:    getNestedUint64(swap, "used"),
		KSMShared:   getNestedUint64(ksm, "shared"),
		CPUModel:    getString(cpuinfo, "model"),
		CPUSockets:  getUint64(cpuinfo, "sockets"),
		CPUCores:    getUint64(cpuinfo, "cores"),
		CPUMHz:      fmt.Sprint(cpuinfo["mhz"]),
		Kernel:      getString(payload, "kversion"),
	}
	if cpuinfo["mhz"] == nil {
		nodeStatus.CPUMHz = ""
	}

	if nodeStatus.PVEVersion == "" {
		version, err := c.Client.Version(ctx)
		if err == nil {
			nodeStatus.PVEVersion = version.Release
		}
	}

	return &nodeStatus, nil
}

func getNestedMap(m map[string]any, key string) map[string]any {
	if nested, ok := m[key].(map[string]any); ok {
		return nested
	}
	return map[string]any{}
}

func getFloat64(m map[string]any, key string) float64 {
	switch v := m[key].(type) {
	case float64:
		return v
	case int:
		return float64(v)
	case int64:
		return float64(v)
	case uint64:
		return float64(v)
	}
	return 0
}

func getNestedUint64(m map[string]any, key string) uint64 {
	switch v := m[key].(type) {
	case float64:
		return uint64(v)
	case int:
		return uint64(v)
	case int64:
		return uint64(v)
	case uint64:
		return v
	}
	return 0
}

func getStringSlice(m map[string]any, key string) []string {
	list, ok := m[key].([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(list))
	for _, v := range list {
		out = append(out, fmt.Sprint(v))
	}
	return out
}

func getString(m map[string]any, key string) string {
	if v, ok := m[key].(string); ok {
		return v
	}
	return ""
}

func getUint64(m map[string]any, key string) uint64 {
	switch v := m[key].(type) {
	case float64:
		return uint64(v)
	case int:
		return uint64(v)
	case int64:
		return uint64(v)
	case uint64:
		return v
	}
	return 0
}

func (c *ProxmoxClient) GetNodeStorage(ctx context.Context, nodeName string) ([]map[string]any, error) {
	node, err := c.Client.Node(ctx, nodeName)
	if err != nil {
		return nil, fmt.Errorf("failed to get node: %w", err)
	}

	storages, err := node.Storages(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get storage: %w", err)
	}

	result := make([]map[string]any, 0, len(storages))
	for _, s := range storages {
		result = append(result, map[string]any{
			"storage":       s.Name,
			"type":          s.Type,
			"content":       s.Content,
			"enabled":       s.Enabled == 1,
			"active":        s.Active == 1,
			"avail":         s.Avail,
			"total":         s.Total,
			"used":          s.Used,
			"used_fraction": s.UsedFraction,
			"shared":        s.Shared == 1,
		})
	}

	return result, nil
}

func (c *ProxmoxClient) GetNodeNetwork(ctx context.Context, nodeName string) ([]map[string]any, error) {
	node, err := c.Client.Node(ctx, nodeName)
	if err != nil {
		return nil, fmt.Errorf("failed to get node: %w", err)
	}

	networks, err := node.Networks(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get network: %w", err)
	}

	result := make([]map[string]any, 0, len(networks))
	for _, net := range networks {
		result = append(result, map[string]any{
			"iface":             net.Iface,
			"type":              net.Type,
			"active":            net.Active,
			"autostart":         net.Autostart == 1,
			"bridge_ports":      net.BridgePorts,
			"bridge_vlan_aware": net.BridgeVLANAware == 1,
			"bridge_stp":        net.BridgeStp,
			"bridge_fd":         net.BridgeFd,
			"cidr":              net.CIDR,
			"cidr6":             net.CIDR6,
			"gateway":           net.Gateway,
			"gateway6":          net.Gateway6,
			"mtu":               net.MTU,
			"vlan_id":           net.VLANID,
			"vlan_raw_device":   net.VLANRawDevice,
			"comments":          net.Comments,
			"address":           net.Address,
			"address6":          net.Address6,
		})
	}

	return result, nil
}

func (c *ProxmoxClient) GetNodeDiskList(ctx context.Context, nodeName string) ([]map[string]any, error) {
	var rawResult any
	err := c.Client.Get(ctx, "/nodes/"+nodeName+"/disks/list", &rawResult)
	if err != nil {
		return nil, fmt.Errorf("failed to get disk list: %w", err)
	}

	var result []any
	switch v := rawResult.(type) {
	case []any:
		result = v
	case map[string]any:
		if data, ok := v["data"].([]any); ok {
			result = data
		}
	}

	disks := make([]map[string]any, 0, len(result))
	for _, entry := range result {
		if entryMap, ok := entry.(map[string]any); ok {
			disks = append(disks, entryMap)
		}
	}

	return disks, nil
}

// GetNodeFirewallConfig returns the node firewall rules. PVE answers with
// an array of rule objects.
func (c *ProxmoxClient) GetNodeFirewallConfig(ctx context.Context, nodeName string) ([]any, error) {
	var rules []any
	if err := c.Client.Get(ctx, "/nodes/"+nodeName+"/firewall/rules", &rules); err != nil {
		return nil, fmt.Errorf("failed to get firewall config: %w", err)
	}
	if rules == nil {
		rules = []any{}
	}
	return rules, nil
}

func (c *ProxmoxClient) GetNodeQemu(ctx context.Context, nodeName string) ([]map[string]any, error) {
	node, err := c.Client.Node(ctx, nodeName)
	if err != nil {
		return nil, fmt.Errorf("failed to get node: %w", err)
	}

	vms, err := node.VirtualMachines(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get qemu VMs: %w", err)
	}

	// PVE does not report disk usage for VMs (vm.Disk is always 0), so
	// "disk" carries the provisioned size, as does "maxdisk".
	result := make([]map[string]any, 0, len(vms))
	for _, vm := range vms {
		result = append(result, map[string]any{
			"vmid":       vm.VMID,
			"name":       vm.Name,
			"status":     vm.Status,
			"node":       vm.Node,
			"cpu":        vm.CPU * 100,
			"cpus":       vm.CPUs,
			"memory":     vm.Mem,
			"maxmem":     vm.MaxMem,
			"disk":       vm.MaxDisk,
			"maxdisk":    vm.MaxDisk,
			"disk_read":  vm.DiskRead,
			"disk_write": vm.DiskWrite,
			"net_in":     vm.NetIn,
			"net_out":    vm.Netout,
			"uptime":     vm.Uptime,
			"tags":       vm.Tags,
			"template":   vm.Template,
			"lock":       vm.Lock,
			"qmp_status": vm.QMPStatus,
			"agent":      vm.Agent,
		})
	}

	return result, nil
}

// GetNodeLXC returns /nodes/{node}/lxc as PVE reports it (cpu, mem, disk,
// netin/out, diskread/write, lock, template...), plus the node name.
func (c *ProxmoxClient) GetNodeLXC(ctx context.Context, nodeName string) ([]map[string]any, error) {
	var containers []map[string]any
	if err := c.Client.Get(ctx, "/nodes/"+nodeName+"/lxc", &containers); err != nil {
		return nil, fmt.Errorf("failed to get lxc containers: %w", err)
	}

	result := make([]map[string]any, 0, len(containers))
	for _, ct := range containers {
		if ct == nil {
			continue
		}
		ct["node"] = nodeName
		if _, ok := ct["status"]; !ok {
			ct["status"] = "unknown"
		}
		result = append(result, ct)
	}
	sort.SliceStable(result, func(i, j int) bool {
		return getUint64(result[i], "vmid") < getUint64(result[j], "vmid")
	})

	return result, nil
}

func (c *ProxmoxClient) GetVMConfig(ctx context.Context, nodeName string, vmid int) (map[string]any, error) {
	node, err := c.Client.Node(ctx, nodeName)
	if err != nil {
		return nil, fmt.Errorf("failed to get node: %w", err)
	}

	vm, err := node.VirtualMachine(ctx, vmid)
	if err != nil {
		return nil, fmt.Errorf("failed to get VM %d: %w", vmid, err)
	}
	if err := vm.Ping(ctx); err != nil {
		return nil, fmt.Errorf("failed to ping VM %d: %w", vmid, err)
	}

	cfg := vm.VirtualMachineConfig

	nets := cfg.MergeNets()
	disks := cfg.MergeDisks()

	netsResult := make([]map[string]any, 0, len(nets))
	for name, config := range nets {
		netsResult = append(netsResult, map[string]any{
			"name":   name,
			"config": config,
		})
	}

	disksResult := make([]map[string]any, 0, len(disks))
	for name, config := range disks {
		disksResult = append(disksResult, map[string]any{
			"name":   name,
			"config": config,
		})
	}

	return map[string]any{
		"vmid":    vm.VMID,
		"name":    vm.Name,
		"status":  vm.Status,
		"machine": cfg.Machine,
		"bios":    cfg.Bios,
		"ostype":  cfg.OSType,
		"cpu":     cfg.CPU,
		"cores":   cfg.Cores,
		"sockets": cfg.Sockets,
		"memory":  cfg.Memory,
		"balloon": cfg.Balloon,
		"nets":    netsResult,
		"disks":   disksResult,
	}, nil
}

func (c *ProxmoxClient) GetNodeFirewallRules(ctx context.Context, nodeName string) ([]map[string]any, error) {
	node, err := c.Client.Node(ctx, nodeName)
	if err != nil {
		return nil, fmt.Errorf("failed to get node: %w", err)
	}

	rules, err := node.FirewallGetRules(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get firewall rules: %w", err)
	}

	result := make([]map[string]any, 0, len(rules))
	for _, rule := range rules {
		result = append(result, map[string]any{
			"action":    rule.Action,
			"type":      rule.Type,
			"comment":   rule.Comment,
			"enabled":   rule.Enable,
			"pos":       rule.Pos,
			"dest":      rule.Dest,
			"dport":     rule.Dport,
			"source":    rule.Source,
			"sport":     rule.Sport,
			"proto":     rule.Proto,
			"icmp_type": rule.IcmpType,
			"log":       rule.Log,
			"macro":     rule.Macro,
			"iface":     rule.Iface,
		})
	}

	return result, nil
}

func (c *ProxmoxClient) GetNodeFirewallOptions(ctx context.Context, nodeName string) (map[string]any, error) {
	node, err := c.Client.Node(ctx, nodeName)
	if err != nil {
		return nil, fmt.Errorf("failed to get node: %w", err)
	}

	options, err := node.FirewallOptionGet(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to get firewall options: %w", err)
	}

	return map[string]any{
		"enable":                               options.Enable,
		"log_level_in":                         options.LogLevelIn,
		"log_level_out":                        options.LogLevelOut,
		"log_nf_conntrack":                     options.LogNfConntrack,
		"ntp":                                  options.Ntp,
		"nf_conntrack_allow_invalid":           options.NFConntrackAllowInvalid,
		"nf_conntrack_max":                     options.NFConntrackMax,
		"nf_conntrack_tcp_timeout_established": options.NFConntrackTCPTimeoutEstablished,
		"nf_conntrack_tcp_timeout_syn_recv":    options.NFConntrackTCPTimeoutSynRecv,
		"nosmurfs":                             options.Nosmurfs,
		"protection_synflood":                  options.ProtectionSynflood,
		"protection_synflood_burst":            options.ProtectionSynfloodBurst,
		"protection_synflood_rate":             options.ProtectionSynfloodRate,
		"smurf_log_level":                      options.SmurfLogLevel,
		"tcp_flags_log_level":                  options.TCPFlagsLogLevel,
		"tcpflags":                             options.TCPflags,
	}, nil
}

func extractArrayPayload(result any) ([]any, bool) {
	if data, ok := result.([]any); ok {
		return data, true
	}

	if resultMap, ok := result.(map[string]any); ok {
		if data, ok := resultMap["data"].([]any); ok {
			return data, true
		}
	}

	return nil, false
}

func extractMapPayload(result any) (map[string]any, bool) {
	if data, ok := result.(map[string]any); ok {
		if nestedData, ok := data["data"].(map[string]any); ok {
			return nestedData, true
		}
		return data, true
	}

	return nil, false
}

func (c *ProxmoxClient) GetNodeServices(ctx context.Context, nodeName string) ([]map[string]any, error) {
	var result any
	err := c.Client.Get(ctx, "/nodes/"+nodeName+"/services", &result)
	if err != nil {
		return nil, fmt.Errorf("failed to get services: %w", err)
	}

	data, ok := extractArrayPayload(result)
	if !ok {
		return nil, fmt.Errorf("unexpected services response format")
	}

	services := make([]map[string]any, 0, len(data))
	for _, entry := range data {
		if entryMap, ok := entry.(map[string]any); ok {
			services = append(services, entryMap)
		}
	}

	return services, nil
}

func (c *ProxmoxClient) GetNodeTasks(ctx context.Context, nodeName string) ([]map[string]any, error) {
	var result any
	err := c.Client.Get(ctx, "/nodes/"+nodeName+"/tasks", &result)
	if err != nil {
		return nil, fmt.Errorf("failed to get tasks: %w", err)
	}

	data, ok := extractArrayPayload(result)
	if !ok {
		return nil, fmt.Errorf("unexpected tasks response format")
	}

	tasks := make([]map[string]any, 0, len(data))
	for _, entry := range data {
		if entryMap, ok := entry.(map[string]any); ok {
			tasks = append(tasks, entryMap)
		}
	}

	return tasks, nil
}

func (c *ProxmoxClient) GetNodeTaskStatus(ctx context.Context, nodeName, upid string) (map[string]any, error) {
	var result any
	err := c.Client.Get(ctx, "/nodes/"+nodeName+"/tasks/"+upid+"/status", &result)
	if err != nil {
		return nil, fmt.Errorf("failed to get task status: %w", err)
	}

	data, ok := extractMapPayload(result)
	if !ok {
		return nil, fmt.Errorf("unexpected task status response format")
	}

	return data, nil
}

func (c *ProxmoxClient) GetNodeDNS(ctx context.Context, nodeName string) (map[string]any, error) {
	var result any
	err := c.Client.Get(ctx, "/nodes/"+nodeName+"/dns", &result)
	if err != nil {
		return nil, fmt.Errorf("failed to get dns: %w", err)
	}

	data, ok := extractMapPayload(result)
	if !ok {
		return nil, fmt.Errorf("unexpected dns response format")
	}

	return data, nil
}

func (c *ProxmoxClient) GetNodeTime(ctx context.Context, nodeName string) (map[string]any, error) {
	var result any
	err := c.Client.Get(ctx, "/nodes/"+nodeName+"/time", &result)
	if err != nil {
		return nil, fmt.Errorf("failed to get time: %w", err)
	}

	data, ok := extractMapPayload(result)
	if !ok {
		return nil, fmt.Errorf("unexpected time response format")
	}

	return data, nil
}

func (c *ProxmoxClient) GetNodeSyslog(ctx context.Context, nodeName string, lines int) ([]string, error) {
	var result any
	err := c.Client.Get(ctx, "/nodes/"+nodeName+"/syslog?start=0&limit=50", &result)
	if err != nil {
		return nil, fmt.Errorf("failed to get node syslog: %w", err)
	}

	data, ok := extractArrayPayload(result)
	if !ok {
		return nil, fmt.Errorf("unexpected syslog response format (token pode não ter permissão Sys.Syslog): %T %+v", result, result)
	}

	logs := make([]string, 0, len(data))
	for _, entry := range data {
		switch entryValue := entry.(type) {
		case string:
			logs = append(logs, entryValue)
		case map[string]any:
			entryMap := entryValue
			if t, ok := entryMap["t"].(string); ok {
				logs = append(logs, t)
			} else if msg, ok := entryMap["msg"].(string); ok {
				logs = append(logs, msg)
			}
		}
	}

	return logs, nil
}

func (c *ProxmoxClient) GetNodeDisks(ctx context.Context, nodeName string) ([]map[string]any, error) {
	var rawResult any
	err := c.Client.Get(ctx, "/nodes/"+nodeName+"/disks/list", &rawResult)
	if err != nil {
		return nil, fmt.Errorf("failed to get disks: %w", err)
	}

	var result []any
	switch v := rawResult.(type) {
	case []any:
		result = v
	case map[string]any:
		if data, ok := v["data"].([]any); ok {
			result = data
		}
	}

	disks := make([]map[string]any, 0, len(result))
	for _, entry := range result {
		if entryMap, ok := entry.(map[string]any); ok {
			disks = append(disks, entryMap)
		}
	}

	return disks, nil
}

func (c *ProxmoxClient) GetNodeRRDData(ctx context.Context, nodeName, timeframe, cf string) ([]map[string]any, error) {
	if timeframe == "" {
		timeframe = "hour"
	}
	if cf == "" {
		cf = "AVERAGE"
	}
	var result any
	err := c.Client.Get(ctx, "/nodes/"+nodeName+"/rrddata?timeframe="+timeframe+"&cf="+cf, &result)
	if err != nil {
		return nil, fmt.Errorf("failed to get rrddata: %w", err)
	}

	var entries []any
	switch v := result.(type) {
	case []any:
		entries = v
	case map[string]any:
		if data, ok := v["data"].([]any); ok {
			entries = data
		}
	}
	if entries == nil {
		return nil, fmt.Errorf("unexpected rrddata response format")
	}

	rrddata := make([]map[string]any, 0, len(entries))
	for _, entry := range entries {
		if entryMap, ok := entry.(map[string]any); ok {
			rrddata = append(rrddata, entryMap)
		}
	}

	return rrddata, nil
}

func (c *ProxmoxClient) GetNodeJournal(ctx context.Context, nodeName string, lines int) ([]map[string]any, error) {
	var result any
	err := c.Client.Get(ctx, "/nodes/"+nodeName+"/journal", &result)
	if err != nil {
		return nil, fmt.Errorf("failed to get journal: %w", err)
	}

	var raw []any
	switch v := result.(type) {
	case []any:
		raw = v
	case map[string]any:
		if data, ok := v["data"].([]any); ok {
			raw = data
		}
	}
	if raw == nil {
		return nil, fmt.Errorf("unexpected journal response format")
	}

	entries := make([]map[string]any, 0, len(raw))
	for _, entry := range raw {
		if entryMap, ok := entry.(map[string]any); ok {
			entries = append(entries, entryMap)
		}
	}

	return entries, nil
}

func (c *ProxmoxClient) GetNodeNetstat(ctx context.Context, nodeName string) ([]map[string]any, error) {
	var result map[string]any
	err := c.Client.Get(ctx, "/nodes/"+nodeName+"/netstat", &result)
	if err != nil {
		return nil, fmt.Errorf("failed to get netstat: %w", err)
	}

	data, ok := result["data"].([]any)
	if !ok {
		return nil, fmt.Errorf("unexpected netstat response format")
	}

	entries := make([]map[string]any, 0, len(data))
	for _, entry := range data {
		if entryMap, ok := entry.(map[string]any); ok {
			entries = append(entries, entryMap)
		}
	}

	return entries, nil
}

func (c *ProxmoxClient) GetNodeFirewallLog(ctx context.Context, nodeName string) ([]map[string]any, error) {
	var result map[string]any
	err := c.Client.Get(ctx, "/nodes/"+nodeName+"/firewall/log", &result)
	if err != nil {
		return nil, fmt.Errorf("failed to get firewall log: %w", err)
	}

	data, ok := result["data"].([]any)
	if !ok {
		return nil, fmt.Errorf("unexpected firewall log response format")
	}

	logs := make([]map[string]any, 0, len(data))
	for _, entry := range data {
		if entryMap, ok := entry.(map[string]any); ok {
			logs = append(logs, entryMap)
		}
	}

	return logs, nil
}

func (c *ProxmoxClient) GetNodeHardwarePCI(ctx context.Context, nodeName string) ([]map[string]any, error) {
	var result map[string]any
	err := c.Client.Get(ctx, "/nodes/"+nodeName+"/hardware/pci", &result)
	if err != nil {
		return nil, fmt.Errorf("failed to get pci devices: %w", err)
	}

	data, ok := result["data"].([]any)
	if !ok {
		return nil, fmt.Errorf("unexpected pci devices response format")
	}

	devices := make([]map[string]any, 0, len(data))
	for _, entry := range data {
		if entryMap, ok := entry.(map[string]any); ok {
			devices = append(devices, entryMap)
		}
	}

	return devices, nil
}

func (c *ProxmoxClient) GetNodeHardwareUSB(ctx context.Context, nodeName string) ([]map[string]any, error) {
	var result map[string]any
	err := c.Client.Get(ctx, "/nodes/"+nodeName+"/hardware/usb", &result)
	if err != nil {
		return nil, fmt.Errorf("failed to get usb devices: %w", err)
	}

	data, ok := result["data"].([]any)
	if !ok {
		return nil, fmt.Errorf("unexpected usb devices response format")
	}

	devices := make([]map[string]any, 0, len(data))
	for _, entry := range data {
		if entryMap, ok := entry.(map[string]any); ok {
			devices = append(devices, entryMap)
		}
	}

	return devices, nil
}

func (c *ProxmoxClient) GetNodeScanNFS(ctx context.Context, nodeName string) ([]map[string]any, error) {
	return c.getNodeScan(ctx, nodeName, "nfs")
}

func (c *ProxmoxClient) GetNodeScanLVM(ctx context.Context, nodeName string) ([]map[string]any, error) {
	return c.getNodeScan(ctx, nodeName, "lvm")
}

func (c *ProxmoxClient) GetNodeScanISCSI(ctx context.Context, nodeName string) ([]map[string]any, error) {
	return c.getNodeScan(ctx, nodeName, "iscsi")
}

func (c *ProxmoxClient) GetNodeScanZFS(ctx context.Context, nodeName string) ([]map[string]any, error) {
	return c.getNodeScan(ctx, nodeName, "zfs")
}

func (c *ProxmoxClient) getNodeScan(ctx context.Context, nodeName, scanType string) ([]map[string]any, error) {
	var result map[string]any
	err := c.Client.Get(ctx, "/nodes/"+nodeName+"/scan/"+scanType, &result)
	if err != nil {
		return nil, fmt.Errorf("failed to get scan %s: %w", scanType, err)
	}

	data, ok := result["data"].([]any)
	if !ok {
		return nil, fmt.Errorf("unexpected scan response format")
	}

	items := make([]map[string]any, 0, len(data))
	for _, entry := range data {
		if entryMap, ok := entry.(map[string]any); ok {
			items = append(items, entryMap)
		}
	}

	return items, nil
}

func (c *ProxmoxClient) GetNodeAptRepositories(ctx context.Context, nodeName string) ([]map[string]any, error) {
	var rawResult any
	err := c.Client.Get(ctx, "/nodes/"+nodeName+"/apt/repositories", &rawResult)
	if err != nil {
		return nil, fmt.Errorf("failed to get apt repositories: %w", err)
	}

	var filesMap map[string]any
	switch v := rawResult.(type) {
	case map[string]any:
		if data, ok := v["data"].(map[string]any); ok {
			filesMap = data
		} else {
			filesMap = v
		}
	}

	repos := make([]map[string]any, 0)
	for filePath, handlesAny := range filesMap {
		handles, ok := handlesAny.(map[string]any)
		if !ok {
			continue
		}
		for handle, linesAny := range handles {
			lines := []string{}
			if arr, ok := linesAny.([]any); ok {
				for _, line := range arr {
					if s, ok := line.(string); ok {
						lines = append(lines, s)
					}
				}
			}
			enabled := true
			if len(lines) == 0 {
				enabled = false
			}
			repos = append(repos, map[string]any{
				"file":    filePath,
				"handle":  handle,
				"repos":   lines,
				"enabled": enabled,
			})
		}
	}

	sort.SliceStable(repos, func(i, j int) bool {
		fi, _ := repos[i]["file"].(string)
		fj, _ := repos[j]["file"].(string)
		if fi != fj {
			return fi < fj
		}
		hi, _ := repos[i]["handle"].(string)
		hj, _ := repos[j]["handle"].(string)
		return hi < hj
	})

	return repos, nil
}

func (c *ProxmoxClient) GetNodeAptVersions(ctx context.Context, nodeName string) ([]map[string]any, error) {
	var result []any
	err := c.Client.Get(ctx, "/nodes/"+nodeName+"/apt/versions", &result)
	if err != nil {
		return nil, fmt.Errorf("failed to get apt versions: %w", err)
	}

	versions := make([]map[string]any, 0, len(result))
	for _, entry := range result {
		if entryMap, ok := entry.(map[string]any); ok {
			versions = append(versions, entryMap)
		}
	}

	return versions, nil
}

func (c *ProxmoxClient) GetNodeAptChangelog(ctx context.Context, nodeName, packageName string) (string, error) {
	var rawResult any
	err := c.Client.GetWithParams(ctx, "/nodes/"+nodeName+"/apt/changelog", map[string]any{
		"name": packageName,
	}, &rawResult)
	if err != nil {
		return "", fmt.Errorf("failed to get apt changelog: %w", err)
	}

	switch v := rawResult.(type) {
	case string:
		return v, nil
	case map[string]any:
		if data, ok := v["data"].(string); ok {
			return data, nil
		}
	}

	return "", fmt.Errorf("unexpected apt changelog response format")
}

func (c *ProxmoxClient) GetNodeStorageContent(ctx context.Context, nodeName, storageName string) ([]map[string]any, error) {
	var result any
	err := c.Client.Get(ctx, "/nodes/"+nodeName+"/storage/"+storageName+"/content", &result)
	if err != nil {
		return nil, fmt.Errorf("failed to get storage content: %w", err)
	}

	data, ok := extractArrayPayload(result)
	if !ok {
		return nil, fmt.Errorf("unexpected storage content response format")
	}

	content := make([]map[string]any, 0, len(data))
	for _, entry := range data {
		if entryMap, ok := entry.(map[string]any); ok {
			content = append(content, entryMap)
		}
	}

	return content, nil
}
