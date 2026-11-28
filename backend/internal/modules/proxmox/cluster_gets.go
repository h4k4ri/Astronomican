package proxmox

import (
	"context"
	"fmt"
	"strings"
)

type clusterReadClient interface {
	Get(ctx context.Context, path string, v interface{}) error
	GetWithParams(ctx context.Context, path string, d interface{}, v interface{}) error
}

type ClusterGetEndpoint struct {
	Name        string         `json:"name"`
	Path        string         `json:"path"`
	Params      map[string]any `json:"params,omitempty"`
	Description string         `json:"description,omitempty"`
	Required    bool           `json:"required,omitempty"`
}

type ClusterGETResult struct {
	Name   string         `json:"name"`
	Path   string         `json:"path"`
	Params map[string]any `json:"params,omitempty"`
	Data   any            `json:"data,omitempty"`
	Error  string         `json:"error,omitempty"`
}

// ClusterRawGet performs a raw GET against the proxmox client and returns the
// decoded payload as-is.
func ClusterRawGet(ctx context.Context, client clusterReadClient, path string, params map[string]any) (any, error) {
	var out any

	if len(params) > 0 {
		if err := client.GetWithParams(ctx, normalizeClusterPath(path), params, &out); err != nil {
			return nil, err
		}
		return out, nil
	}

	if err := client.Get(ctx, normalizeClusterPath(path), &out); err != nil {
		return nil, err
	}

	return out, nil
}

// GetRaw is a convenience wrapper for raw reads on a proxmox client.
func (c *ProxmoxClient) GetRaw(ctx context.Context, path string) (any, error) {
	return ClusterRawGet(ctx, c.Client, path, nil)
}

// GetRawWithParams is a convenience wrapper for raw reads with query params.
func (c *ProxmoxClient) GetRawWithParams(ctx context.Context, path string, params map[string]any) (any, error) {
	return ClusterRawGet(ctx, c.Client, path, params)
}

func normalizeClusterPath(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return "/"
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	for strings.Contains(path, "//") {
		path = strings.ReplaceAll(path, "//", "/")
	}
	return path
}

func CollectClusterGETs(ctx context.Context, client clusterReadClient, endpoints []ClusterGetEndpoint) []ClusterGETResult {
	results := make([]ClusterGETResult, 0, len(endpoints))

	for _, ep := range endpoints {
		data, err := ClusterRawGet(ctx, client, ep.Path, ep.Params)

		result := ClusterGETResult{
			Name:   ep.Name,
			Path:   normalizeClusterPath(ep.Path),
			Params: ep.Params,
			Data:   data,
		}

		if err != nil {
			result.Data = nil
			result.Error = err.Error()
		}

		results = append(results, result)
	}

	return results
}

func DiscoverChildren(ctx context.Context, client clusterReadClient, path string) ([]string, error) {
	raw, err := ClusterRawGet(ctx, client, path, nil)
	if err != nil {
		return nil, err
	}

	items := extractClusterItems(raw)
	children := make([]string, 0, len(items))
	basePath := normalizeClusterPath(path)

	for _, item := range items {
		name := firstClusterString(item, "name", "subdir", "id", "sid")
		if name == "" {
			continue
		}
		children = append(children, basePath+"/"+name)
	}

	return children, nil
}

func extractClusterItems(raw any) []map[string]any {
	switch v := raw.(type) {
	case []any:
		items := make([]map[string]any, 0, len(v))
		for _, entry := range v {
			if m, ok := entry.(map[string]any); ok {
				items = append(items, m)
			}
		}
		return items
	case map[string]any:
		if data, ok := v["data"].([]any); ok {
			items := make([]map[string]any, 0, len(data))
			for _, entry := range data {
				if m, ok := entry.(map[string]any); ok {
					items = append(items, m)
				}
			}
			return items
		}
		if data, ok := v["data"].(map[string]any); ok {
			return []map[string]any{data}
		}
	}

	return nil
}

func firstClusterString(m map[string]any, keys ...string) string {
	for _, key := range keys {
		if value, ok := m[key].(string); ok && value != "" {
			return value
		}
	}
	return ""
}

var ClusterCoreGETs = []ClusterGetEndpoint{
	{
		Name:        "cluster_index",
		Path:        "/cluster",
		Description: "Lista os subpaths disponíveis no cluster.",
		Required:    true,
	},
	{
		Name:        "cluster_status",
		Path:        "/cluster/status",
		Description: "Status do cluster, quorum e nodes.",
		Required:    true,
	},
	{
		Name:        "cluster_resources_all",
		Path:        "/cluster/resources",
		Description: "Recursos cluster-wide.",
		Required:    true,
	},
	{
		Name:        "cluster_tasks",
		Path:        "/cluster/tasks",
		Description: "Tasks recentes do cluster.",
		Required:    true,
	},
	{
		Name:        "cluster_options",
		Path:        "/cluster/options",
		Description: "Opções do datacenter.",
		Required:    true,
	},
	{
		Name:        "cluster_log",
		Path:        "/cluster/log",
		Params:      map[string]any{"max": 100},
		Description: "Últimos logs do cluster.",
	},
	{
		Name:        "cluster_nextid",
		Path:        "/cluster/nextid",
		Description: "Próximo VMID livre.",
	},
}

var ClusterBackupGETs = []ClusterGetEndpoint{
	{
		Name:        "backup_index",
		Path:        "/cluster/backup",
		Description: "Lista jobs de backup configurados no datacenter.",
	},
	{
		Name:        "backup_info",
		Path:        "/cluster/backup-info",
		Description: "Informações agregadas de backup.",
	},
}

var ClusterHAGETs = []ClusterGetEndpoint{
	{
		Name:        "ha_index",
		Path:        "/cluster/ha",
		Description: "Index do módulo HA.",
	},
	{
		Name:        "ha_resources",
		Path:        "/cluster/ha/resources",
		Description: "Recursos configurados no HA.",
	},
	{
		Name:        "ha_groups",
		Path:        "/cluster/ha/groups",
		Description: "Grupos HA.",
	},
	{
		Name:        "ha_status_current",
		Path:        "/cluster/ha/status/current",
		Description: "Status atual do HA.",
	},
}

var ClusterFirewallGETs = []ClusterGetEndpoint{
	{
		Name:        "firewall_index",
		Path:        "/cluster/firewall",
		Description: "Index do firewall do cluster.",
	},
	{
		Name:        "firewall_options",
		Path:        "/cluster/firewall/options",
		Description: "Opções globais do firewall.",
	},
	{
		Name:        "firewall_groups",
		Path:        "/cluster/firewall/groups",
		Description: "Security groups.",
	},
	{
		Name:        "firewall_aliases",
		Path:        "/cluster/firewall/aliases",
		Description: "Aliases globais de firewall.",
	},
	{
		Name:        "firewall_ipsets",
		Path:        "/cluster/firewall/ipset",
		Description: "IPSets globais.",
	},
	{
		Name:        "firewall_rules",
		Path:        "/cluster/firewall/rules",
		Description: "Regras globais do firewall.",
	},
}

var ClusterMetricsGETs = []ClusterGetEndpoint{
	{
		Name:        "metrics_index",
		Path:        "/cluster/metrics",
		Description: "Index de métricas.",
	},
	{
		Name:        "metrics_servers",
		Path:        "/cluster/metrics/server",
		Description: "Servidores externos de métricas configurados.",
	},
	{
		Name:        "metrics_export",
		Path:        "/cluster/metrics/export",
		Params:      map[string]any{"history": false, "local-only": false},
		Description: "Exporta métricas atuais do cluster.",
	},
}

var ClusterMappingGETs = []ClusterGetEndpoint{
	{
		Name:        "mapping_index",
		Path:        "/cluster/mapping",
		Description: "Index de mappings.",
	},
	{
		Name:        "mapping_pci",
		Path:        "/cluster/mapping/pci",
		Description: "Mappings PCI.",
	},
	{
		Name:        "mapping_usb",
		Path:        "/cluster/mapping/usb",
		Description: "Mappings USB.",
	},
	{
		Name:        "mapping_dir",
		Path:        "/cluster/mapping/dir",
		Description: "Mappings de diretórios.",
	},
}

var ClusterConfigGETs = []ClusterGetEndpoint{
	{
		Name:        "config_index",
		Path:        "/cluster/config",
		Description: "Index da configuração de cluster.",
	},
	{
		Name:        "config_nodes",
		Path:        "/cluster/config/nodes",
		Description: "Nodes configurados no cluster.",
	},
	{
		Name:        "config_totem",
		Path:        "/cluster/config/totem",
		Description: "Configuração corosync/totem.",
	},
	{
		Name:        "config_join",
		Path:        "/cluster/config/join",
		Description: "Informações para join no cluster.",
	},
	{
		Name:        "config_apiversion",
		Path:        "/cluster/config/apiversion",
		Description: "Versão da API de cluster config.",
	},
}

var ClusterSDNGETs = []ClusterGetEndpoint{
	{
		Name:        "sdn_index",
		Path:        "/cluster/sdn",
		Description: "Index SDN.",
	},
	{
		Name:        "sdn_zones",
		Path:        "/cluster/sdn/zones",
		Description: "Zonas SDN.",
	},
	{
		Name:        "sdn_vnets",
		Path:        "/cluster/sdn/vnets",
		Description: "VNets SDN.",
	},
	{
		Name:        "sdn_subnets",
		Path:        "/cluster/sdn/subnets",
		Description: "Subnets SDN.",
	},
}

var ClusterCephGETs = []ClusterGetEndpoint{
	{
		Name:        "ceph_index",
		Path:        "/cluster/ceph",
		Description: "Index Ceph cluster-wide.",
	},
	{
		Name:        "ceph_status",
		Path:        "/cluster/ceph/status",
		Description: "Status Ceph cluster-wide.",
	},
}

var ClusterJobsNotificationsGETs = []ClusterGetEndpoint{
	{
		Name:        "jobs_index",
		Path:        "/cluster/jobs",
		Description: "Index de jobs do cluster.",
	},
	{
		Name:        "notifications_index",
		Path:        "/cluster/notifications",
		Description: "Index de notificações.",
	},
}

var ClusterBulkActionGETs = []ClusterGetEndpoint{
	{
		Name:        "bulk_action_index",
		Path:        "/cluster/bulk-action",
		Description: "Index de bulk actions.",
	},
	{
		Name:        "bulk_action_guest_index",
		Path:        "/cluster/bulk-action/guest",
		Description: "Lista ações disponíveis para guests.",
	},
}

var ClusterAllGETs = []ClusterGetEndpoint{
	{Name: "cluster_index", Path: "/cluster", Required: true},
	{Name: "cluster_status", Path: "/cluster/status", Required: true},
	{Name: "cluster_resources_all", Path: "/cluster/resources", Required: true},
	{Name: "cluster_resources_vm", Path: "/cluster/resources", Params: map[string]any{"type": "vm"}},
	{Name: "cluster_resources_node", Path: "/cluster/resources", Params: map[string]any{"type": "node"}},
	{Name: "cluster_resources_storage", Path: "/cluster/resources", Params: map[string]any{"type": "storage"}},
	{Name: "cluster_resources_sdn", Path: "/cluster/resources", Params: map[string]any{"type": "sdn"}},
	{Name: "cluster_tasks", Path: "/cluster/tasks", Required: true},
	{Name: "cluster_options", Path: "/cluster/options", Required: true},
	{Name: "cluster_log", Path: "/cluster/log", Params: map[string]any{"max": 100}},
	{Name: "cluster_nextid", Path: "/cluster/nextid"},

	{Name: "backup_index", Path: "/cluster/backup"},
	{Name: "backup_info", Path: "/cluster/backup-info"},

	{Name: "ha_index", Path: "/cluster/ha"},
	{Name: "ha_resources", Path: "/cluster/ha/resources"},
	{Name: "ha_groups", Path: "/cluster/ha/groups"},
	{Name: "ha_status_current", Path: "/cluster/ha/status/current"},

	{Name: "firewall_index", Path: "/cluster/firewall"},
	{Name: "firewall_options", Path: "/cluster/firewall/options"},
	{Name: "firewall_groups", Path: "/cluster/firewall/groups"},
	{Name: "firewall_aliases", Path: "/cluster/firewall/aliases"},
	{Name: "firewall_ipset", Path: "/cluster/firewall/ipset"},
	{Name: "firewall_rules", Path: "/cluster/firewall/rules"},

	{Name: "metrics_index", Path: "/cluster/metrics"},
	{Name: "metrics_servers", Path: "/cluster/metrics/server"},
	{Name: "metrics_export", Path: "/cluster/metrics/export", Params: map[string]any{"history": false, "local-only": false}},

	{Name: "mapping_index", Path: "/cluster/mapping"},
	{Name: "mapping_pci", Path: "/cluster/mapping/pci"},
	{Name: "mapping_usb", Path: "/cluster/mapping/usb"},
	{Name: "mapping_dir", Path: "/cluster/mapping/dir"},

	{Name: "config_index", Path: "/cluster/config"},
	{Name: "config_nodes", Path: "/cluster/config/nodes"},
	{Name: "config_totem", Path: "/cluster/config/totem"},
	{Name: "config_join", Path: "/cluster/config/join"},
	{Name: "config_apiversion", Path: "/cluster/config/apiversion"},

	{Name: "sdn_index", Path: "/cluster/sdn"},
	{Name: "sdn_zones", Path: "/cluster/sdn/zones"},
	{Name: "sdn_vnets", Path: "/cluster/sdn/vnets"},
	{Name: "sdn_subnets", Path: "/cluster/sdn/subnets"},

	{Name: "ceph_index", Path: "/cluster/ceph"},
	{Name: "ceph_status", Path: "/cluster/ceph/status"},

	{Name: "jobs_index", Path: "/cluster/jobs"},
	{Name: "notifications_index", Path: "/cluster/notifications"},

	{Name: "bulk_action_index", Path: "/cluster/bulk-action"},
	{Name: "bulk_action_guest_index", Path: "/cluster/bulk-action/guest"},
}

func ClusterCatalog() []ClusterGetEndpoint {
	catalog := make([]ClusterGetEndpoint, 0, len(ClusterAllGETs))
	catalog = append(catalog, ClusterAllGETs...)
	return catalog
}

func JoinClusterEndpoint(basePath, child string) string {
	basePath = normalizeClusterPath(basePath)
	child = strings.TrimSpace(child)
	child = strings.TrimPrefix(child, "/")
	if child == "" {
		return basePath
	}
	if basePath == "/" {
		return "/" + child
	}
	return basePath + "/" + child
}

func FormatClusterGetError(path string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("cluster GET %s failed: %w", normalizeClusterPath(path), err)
}
