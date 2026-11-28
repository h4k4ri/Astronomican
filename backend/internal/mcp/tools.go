package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/h4k4ri/astronomican/backend/internal/shared/logger"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Backend is the data the MCP tools need.
type Backend interface {
	ListConnections(ctx context.Context) ([]Connection, error)
	GetConnection(ctx context.Context, id string) (*Connection, error)
	RecordAudit(ctx context.Context, e AuditEntry) error
}

// ClientFactory builds a read-only Proxmox client for a connection.
type ClientFactory func(c *Connection) (Reader, error)

type Tools struct {
	backend        Backend
	newClient      ClientFactory
	privileges     *privilegeCache
	log            *logger.Logger
	maxResultBytes int
	names          []string
}

func NewTools(backend Backend, newClient ClientFactory, log *logger.Logger) *Tools {
	return &Tools{
		backend:        backend,
		newClient:      newClient,
		privileges:     newPrivilegeCache(10 * time.Minute),
		log:            log,
		maxResultBytes: 256 << 10,
	}
}

// Names lists every registered tool (used by tests to assert the allowlist).
func (t *Tools) Names() []string { return append([]string(nil), t.names...) }

var (
	reUUID    = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
	reNode    = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9.-]{0,62}$`)
	reStorage = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9._-]{0,99}$`)
	reUPID    = regexp.MustCompile(`^UPID:[A-Za-z0-9._:@!=+-]{1,500}$`)
	reSegment = regexp.MustCompile(`^[A-Za-z0-9._:@!=+-]{1,200}$`)
	reParam   = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,40}$`)
)

// Path segments that are reachable with GET but open interactive channels.
var blockedSegments = map[string]bool{
	"vncwebsocket": true, "vncproxy": true, "termproxy": true, "spiceproxy": true, "mtunnelwebsocket": true,
}

func validConnection(id string) error {
	if !reUUID.MatchString(id) {
		return errors.New("connection_id must be a UUID (see list_connections)")
	}
	return nil
}

func validNode(n string) error {
	if !reNode.MatchString(n) {
		return fmt.Errorf("invalid node name %q", n)
	}
	return nil
}

func validVMID(id int) error {
	if id < 1 || id > 999999999 {
		return fmt.Errorf("invalid vmid %d", id)
	}
	return nil
}

// buildPath joins escaped segments under a fixed prefix.
func buildPath(segments ...string) string {
	escaped := make([]string, len(segments))
	for i, s := range segments {
		escaped[i] = url.PathEscape(s)
	}
	return "/" + strings.Join(escaped, "/")
}

// validateRawPath accepts an API path for proxmox_get. Each segment must be a
// plain identifier: no "..", no query string, no encoded characters.
func validateRawPath(p string) (string, error) {
	if len(p) == 0 || len(p) > 512 || !strings.HasPrefix(p, "/") {
		return "", errors.New("path must start with / and be at most 512 characters")
	}
	p = strings.TrimSuffix(strings.TrimPrefix(p, "/api2/json"), "/")
	if p == "" {
		return "/", nil
	}
	for _, seg := range strings.Split(strings.TrimPrefix(p, "/"), "/") {
		if seg == "." || seg == ".." || !reSegment.MatchString(seg) {
			return "", fmt.Errorf("invalid path segment %q", seg)
		}
		if blockedSegments[strings.ToLower(seg)] {
			return "", fmt.Errorf("path segment %q opens an interactive channel and is not allowed", seg)
		}
	}
	return p, nil
}

func validateParams(params map[string]string) (map[string]string, error) {
	if len(params) == 0 {
		return nil, nil
	}
	if len(params) > 20 {
		return nil, errors.New("at most 20 params")
	}
	for k, v := range params {
		if !reParam.MatchString(k) || len(v) > 200 {
			return nil, fmt.Errorf("invalid param %q", k)
		}
	}
	return params, nil
}

// connect resolves a connection and returns a client whose token has been
// verified to hold audit-only privileges.
func (t *Tools) connect(ctx context.Context, connectionID string) (Reader, error) {
	if err := validConnection(connectionID); err != nil {
		return nil, err
	}
	conn, err := t.backend.GetConnection(ctx, connectionID)
	if err != nil {
		return nil, err
	}
	client, err := t.newClient(conn)
	if err != nil {
		return nil, err
	}
	if err := t.privileges.verify(ctx, conn.ID+"|"+conn.TokenID, client); err != nil {
		return nil, err
	}
	return client, nil
}

func (t *Tools) get(ctx context.Context, connectionID, path string, params map[string]string) (any, error) {
	client, err := t.connect(ctx, connectionID)
	if err != nil {
		return nil, err
	}
	var out any
	if len(params) > 0 {
		err = client.GetWithParams(ctx, path, params, &out)
	} else {
		err = client.Get(ctx, path, &out)
	}
	if err != nil {
		return nil, fmt.Errorf("GET %s: %w", path, err)
	}
	return out, nil
}

func boolPtr(b bool) *bool { return &b }

// readOnlyAnnotations is applied to every tool. There is no other kind.
var readOnlyAnnotations = mcp.ToolAnnotations{
	ReadOnlyHint:    true,
	DestructiveHint: boolPtr(false),
	IdempotentHint:  true,
	OpenWorldHint:   boolPtr(false),
}

// connectionIDOf extracts connection_id from any tool input, for auditing.
func connectionIDOf(in any) string {
	b, _ := json.Marshal(in)
	var m struct {
		ConnectionID string `json:"connection_id"`
	}
	_ = json.Unmarshal(b, &m)
	if reUUID.MatchString(m.ConnectionID) {
		return m.ConnectionID
	}
	return ""
}

// addTool registers a read-only tool with auditing and output limits.
func addTool[In any](t *Tools, srv *mcp.Server, name, description string, run func(ctx context.Context, in In) (any, error)) {
	t.names = append(t.names, name)
	annotations := readOnlyAnnotations
	tool := &mcp.Tool{Name: name, Description: description, Annotations: &annotations}

	mcp.AddTool(srv, tool, func(ctx context.Context, req *mcp.CallToolRequest, in In) (*mcp.CallToolResult, any, error) {
		start := time.Now()
		entry := AuditEntry{Tool: name, Arguments: in, ConnectionID: connectionIDOf(in)}
		if req != nil && req.Extra != nil {
			if ti := req.Extra.TokenInfo; ti != nil {
				entry.UserID = ti.UserID
				if v, ok := ti.Extra["token_id"].(string); ok {
					entry.TokenID = v
				}
			}
			if req.Extra.Header != nil {
				entry.ClientIP = req.Extra.Header.Get(clientIPHeader)
			}
		}

		data, err := run(ctx, in)
		var result *mcp.CallToolResult
		if err == nil {
			result, err = t.render(data)
		}

		entry.Duration = time.Since(start)
		entry.Success = err == nil
		if err != nil {
			entry.Error = err.Error()
		}
		if aerr := t.backend.RecordAudit(context.WithoutCancel(ctx), entry); aerr != nil && t.log != nil {
			t.log.Error("mcp audit write failed: %v", aerr)
		}
		if t.log != nil {
			t.log.Info("mcp tool=%s user=%s connection=%s ok=%t duration=%s", name, entry.UserID, entry.ConnectionID, entry.Success, entry.Duration.Round(time.Millisecond))
		}
		if err != nil {
			return nil, nil, err
		}
		return result, nil, nil
	})
}

func (t *Tools) render(data any) (*mcp.CallToolResult, error) {
	b, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode result: %w", err)
	}
	text := string(b)
	if len(b) > t.maxResultBytes {
		text = string(b[:t.maxResultBytes]) + fmt.Sprintf("\n... [truncated: %d of %d bytes shown; narrow the query]", t.maxResultBytes, len(b))
	}
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: text}}}, nil
}

// --- Tool inputs ---

type noInput struct{}

type connInput struct {
	ConnectionID string `json:"connection_id" jsonschema:"Astronomican connection id (from list_connections)"`
}

type nodeInput struct {
	ConnectionID string `json:"connection_id" jsonschema:"Astronomican connection id (from list_connections)"`
	Node         string `json:"node" jsonschema:"Proxmox node name"`
}

type guestInput struct {
	ConnectionID string `json:"connection_id" jsonschema:"Astronomican connection id (from list_connections)"`
	Node         string `json:"node" jsonschema:"Proxmox node name"`
	VMID         int    `json:"vmid" jsonschema:"VM or container id"`
}

type resourcesInput struct {
	ConnectionID string `json:"connection_id" jsonschema:"Astronomican connection id (from list_connections)"`
	Type         string `json:"type,omitempty" jsonschema:"optional filter: vm, storage, node or sdn"`
}

type storageContentInput struct {
	ConnectionID string `json:"connection_id" jsonschema:"Astronomican connection id (from list_connections)"`
	Node         string `json:"node" jsonschema:"Proxmox node name"`
	Storage      string `json:"storage" jsonschema:"storage id"`
	Content      string `json:"content,omitempty" jsonschema:"optional content filter: images, rootdir, iso, vztmpl, backup, snippets"`
}

type tasksInput struct {
	ConnectionID string `json:"connection_id" jsonschema:"Astronomican connection id (from list_connections)"`
	Node         string `json:"node,omitempty" jsonschema:"optional node; omit for recent tasks across the cluster"`
}

type taskStatusInput struct {
	ConnectionID string `json:"connection_id" jsonschema:"Astronomican connection id (from list_connections)"`
	Node         string `json:"node" jsonschema:"node that ran the task"`
	UPID         string `json:"upid" jsonschema:"task UPID"`
}

type rrdInput struct {
	ConnectionID string `json:"connection_id" jsonschema:"Astronomican connection id (from list_connections)"`
	Node         string `json:"node" jsonschema:"Proxmox node name"`
	Timeframe    string `json:"timeframe,omitempty" jsonschema:"hour, day, week, month or year (default hour)"`
}

type rawGetInput struct {
	ConnectionID string            `json:"connection_id" jsonschema:"Astronomican connection id (from list_connections)"`
	Path         string            `json:"path" jsonschema:"API path under /api2/json, e.g. /cluster/ha/status/current"`
	Params       map[string]string `json:"params,omitempty" jsonschema:"optional query parameters"`
}

func oneOf(v string, allowed ...string) bool {
	for _, a := range allowed {
		if v == a {
			return true
		}
	}
	return false
}

// Register adds every tool to srv. Only reads exist: there is no tool that
// creates, changes, starts, stops or deletes anything.
func (t *Tools) Register(srv *mcp.Server) {
	addTool(t, srv, "list_connections", "List the Proxmox connections (clusters) exposed to this MCP server.",
		func(ctx context.Context, _ noInput) (any, error) {
			return t.backend.ListConnections(ctx)
		})

	addTool(t, srv, "get_version", "Proxmox VE version of a connection.",
		func(ctx context.Context, in connInput) (any, error) {
			return t.get(ctx, in.ConnectionID, "/version", nil)
		})

	addTool(t, srv, "get_cluster_status", "Cluster membership, quorum and node online state.",
		func(ctx context.Context, in connInput) (any, error) {
			return t.get(ctx, in.ConnectionID, "/cluster/status", nil)
		})

	addTool(t, srv, "list_cluster_resources", "All cluster resources (VMs, containers, storage, nodes, SDN) with usage.",
		func(ctx context.Context, in resourcesInput) (any, error) {
			var params map[string]string
			if in.Type != "" {
				if !oneOf(in.Type, "vm", "storage", "node", "sdn") {
					return nil, errors.New("type must be vm, storage, node or sdn")
				}
				params = map[string]string{"type": in.Type}
			}
			return t.get(ctx, in.ConnectionID, "/cluster/resources", params)
		})

	addTool(t, srv, "list_nodes", "Nodes of a cluster with status and usage.",
		func(ctx context.Context, in connInput) (any, error) {
			return t.get(ctx, in.ConnectionID, "/nodes", nil)
		})

	addTool(t, srv, "get_node_status", "Detailed status of one node (CPU, memory, load, kernel, PVE version).",
		func(ctx context.Context, in nodeInput) (any, error) {
			if err := validNode(in.Node); err != nil {
				return nil, err
			}
			return t.get(ctx, in.ConnectionID, buildPath("nodes", in.Node, "status"), nil)
		})

	addTool(t, srv, "list_vms", "QEMU virtual machines on a node.",
		func(ctx context.Context, in nodeInput) (any, error) {
			if err := validNode(in.Node); err != nil {
				return nil, err
			}
			return t.get(ctx, in.ConnectionID, buildPath("nodes", in.Node, "qemu"), nil)
		})

	addTool(t, srv, "get_vm_status", "Current runtime status of a QEMU VM.",
		func(ctx context.Context, in guestInput) (any, error) {
			if err := errors.Join(validNode(in.Node), validVMID(in.VMID)); err != nil {
				return nil, err
			}
			return t.get(ctx, in.ConnectionID, buildPath("nodes", in.Node, "qemu", fmt.Sprint(in.VMID), "status", "current"), nil)
		})

	addTool(t, srv, "get_vm_config", "Configuration of a QEMU VM (CPU, memory, disks, network).",
		func(ctx context.Context, in guestInput) (any, error) {
			if err := errors.Join(validNode(in.Node), validVMID(in.VMID)); err != nil {
				return nil, err
			}
			return t.get(ctx, in.ConnectionID, buildPath("nodes", in.Node, "qemu", fmt.Sprint(in.VMID), "config"), nil)
		})

	addTool(t, srv, "list_vm_snapshots", "Snapshots of a QEMU VM.",
		func(ctx context.Context, in guestInput) (any, error) {
			if err := errors.Join(validNode(in.Node), validVMID(in.VMID)); err != nil {
				return nil, err
			}
			return t.get(ctx, in.ConnectionID, buildPath("nodes", in.Node, "qemu", fmt.Sprint(in.VMID), "snapshot"), nil)
		})

	addTool(t, srv, "list_containers", "LXC containers on a node.",
		func(ctx context.Context, in nodeInput) (any, error) {
			if err := validNode(in.Node); err != nil {
				return nil, err
			}
			return t.get(ctx, in.ConnectionID, buildPath("nodes", in.Node, "lxc"), nil)
		})

	addTool(t, srv, "get_container_status", "Current runtime status of an LXC container.",
		func(ctx context.Context, in guestInput) (any, error) {
			if err := errors.Join(validNode(in.Node), validVMID(in.VMID)); err != nil {
				return nil, err
			}
			return t.get(ctx, in.ConnectionID, buildPath("nodes", in.Node, "lxc", fmt.Sprint(in.VMID), "status", "current"), nil)
		})

	addTool(t, srv, "get_container_config", "Configuration of an LXC container.",
		func(ctx context.Context, in guestInput) (any, error) {
			if err := errors.Join(validNode(in.Node), validVMID(in.VMID)); err != nil {
				return nil, err
			}
			return t.get(ctx, in.ConnectionID, buildPath("nodes", in.Node, "lxc", fmt.Sprint(in.VMID), "config"), nil)
		})

	addTool(t, srv, "list_storage", "Storages available on a node with usage.",
		func(ctx context.Context, in nodeInput) (any, error) {
			if err := validNode(in.Node); err != nil {
				return nil, err
			}
			return t.get(ctx, in.ConnectionID, buildPath("nodes", in.Node, "storage"), nil)
		})

	addTool(t, srv, "list_storage_content", "Volumes stored on a storage (disks, ISOs, templates, backups).",
		func(ctx context.Context, in storageContentInput) (any, error) {
			if err := validNode(in.Node); err != nil {
				return nil, err
			}
			if !reStorage.MatchString(in.Storage) {
				return nil, fmt.Errorf("invalid storage id %q", in.Storage)
			}
			var params map[string]string
			if in.Content != "" {
				if !oneOf(in.Content, "images", "rootdir", "iso", "vztmpl", "backup", "snippets", "import") {
					return nil, errors.New("invalid content filter")
				}
				params = map[string]string{"content": in.Content}
			}
			return t.get(ctx, in.ConnectionID, buildPath("nodes", in.Node, "storage", in.Storage, "content"), params)
		})

	addTool(t, srv, "list_tasks", "Recent tasks, cluster-wide or for one node.",
		func(ctx context.Context, in tasksInput) (any, error) {
			if in.Node == "" {
				return t.get(ctx, in.ConnectionID, "/cluster/tasks", nil)
			}
			if err := validNode(in.Node); err != nil {
				return nil, err
			}
			return t.get(ctx, in.ConnectionID, buildPath("nodes", in.Node, "tasks"), nil)
		})

	addTool(t, srv, "get_task_status", "Status and exit state of a task by UPID.",
		func(ctx context.Context, in taskStatusInput) (any, error) {
			if err := validNode(in.Node); err != nil {
				return nil, err
			}
			if !reUPID.MatchString(in.UPID) {
				return nil, errors.New("invalid UPID")
			}
			return t.get(ctx, in.ConnectionID, buildPath("nodes", in.Node, "tasks", in.UPID, "status"), nil)
		})

	addTool(t, srv, "get_node_rrddata", "Historical CPU, memory, network and disk metrics of a node.",
		func(ctx context.Context, in rrdInput) (any, error) {
			if err := validNode(in.Node); err != nil {
				return nil, err
			}
			tf := in.Timeframe
			if tf == "" {
				tf = "hour"
			}
			if !oneOf(tf, "hour", "day", "week", "month", "year") {
				return nil, errors.New("timeframe must be hour, day, week, month or year")
			}
			return t.get(ctx, in.ConnectionID, buildPath("nodes", in.Node, "rrddata"), map[string]string{"timeframe": tf, "cf": "AVERAGE"})
		})

	addTool(t, srv, "list_backup_jobs", "Scheduled backup (vzdump) jobs of the cluster.",
		func(ctx context.Context, in connInput) (any, error) {
			return t.get(ctx, in.ConnectionID, "/cluster/backup", nil)
		})

	addTool(t, srv, "get_ha_status", "High-availability manager status and resource states.",
		func(ctx context.Context, in connInput) (any, error) {
			return t.get(ctx, in.ConnectionID, "/cluster/ha/status/current", nil)
		})

	addTool(t, srv, "list_cluster_firewall_rules", "Cluster-level firewall rules.",
		func(ctx context.Context, in connInput) (any, error) {
			return t.get(ctx, in.ConnectionID, "/cluster/firewall/rules", nil)
		})

	addTool(t, srv, "proxmox_get",
		"Read any Proxmox VE API path with GET (see https://pve.proxmox.com/pve-docs/api-viewer/). "+
			"Read-only: the server cannot send any other method, and the connection token only holds audit privileges.",
		func(ctx context.Context, in rawGetInput) (any, error) {
			path, err := validateRawPath(in.Path)
			if err != nil {
				return nil, err
			}
			params, err := validateParams(in.Params)
			if err != nil {
				return nil, err
			}
			return t.get(ctx, in.ConnectionID, path, params)
		})
}
