package nodes

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/gorilla/websocket"
	"github.com/h4k4ri/astronomican/backend/internal/shared/authz"
	"github.com/h4k4ri/astronomican/backend/internal/shared/response"
	gp "github.com/luthermonson/go-proxmox"
)

type Handler struct {
	service     *Service
	checkOrigin func(*http.Request) bool
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

// SetOriginChecker installs the allowlist used by the console/shell WebSocket
// upgraders. Browsers do not apply CORS to WebSockets, so without this check
// any site could open a console socket. Unset means every upgrade is refused.
func (h *Handler) SetOriginChecker(check func(*http.Request) bool) {
	h.checkOrigin = check
}

func (h *Handler) originAllowed(r *http.Request) bool {
	if h.checkOrigin == nil {
		return false
	}
	return h.checkOrigin(r)
}

func (h *Handler) RegisterRoutes(r chi.Router) {
	r.With(authz.Require("nodes.read")).Get("/", h.ListNodes)
	r.With(authz.Require("nodes.read")).Get("/metrics", h.GetNodesMetrics)
	r.With(authz.Require("nodes.read")).Get("/{id}", h.GetNode)
	r.With(authz.Require("nodes.read")).Get("/{id}/details", h.GetNodeDetails)
	r.With(authz.Require("nodes.read")).Get("/{id}/services", h.GetNodeServices)
	r.With(authz.Require("nodes.read")).Get("/{id}/tasks", h.GetNodeTasks)
	r.With(authz.Require("nodes.read")).Get("/{id}/tasks/{upid}", h.GetNodeTaskStatus)
	r.With(authz.Require("nodes.read")).Get("/{id}/dns", h.GetNodeDNS)
	r.With(authz.Require("nodes.read")).Get("/{id}/time", h.GetNodeTime)
	r.With(authz.Require("nodes.read")).Get("/{id}/storage", h.GetNodeStorage)
	r.With(authz.Require("nodes.read")).Get("/{id}/storage/{storage}/content", h.GetNodeStorageContent)
	r.With(authz.Require("nodes.read")).Get("/{id}/disks", h.GetNodeDisks)
	r.With(authz.Require("nodes.read")).Get("/{id}/network", h.GetNodeNetwork)
	r.With(authz.Require("nodes.read")).Get("/{id}/rrddata", h.GetNodeRRDData)
	r.With(authz.Require("nodes.read")).Get("/{id}/apt/repositories", h.GetNodeAptRepositories)
	r.With(authz.Require("nodes.read")).Get("/{id}/apt/versions", h.GetNodeAptVersions)
	r.With(authz.Require("nodes.read")).Get("/{id}/apt/changelog", h.GetNodeAptChangelog)
	r.With(authz.Require("nodes.read")).Get("/{id}/hardware/pci", h.GetNodeHardwarePCI)
	r.With(authz.Require("nodes.read")).Get("/{id}/hardware/usb", h.GetNodeHardwareUSB)
	r.With(authz.Require("nodes.read")).Get("/{id}/scan/nfs", h.GetNodeScanNFS)
	r.With(authz.Require("nodes.read")).Get("/{id}/scan/lvm", h.GetNodeScanLVM)
	r.With(authz.Require("nodes.read")).Get("/{id}/scan/iscsi", h.GetNodeScanISCSI)
	r.With(authz.Require("nodes.read")).Get("/{id}/scan/zfs", h.GetNodeScanZFS)
	r.With(authz.Require("nodes.read")).Get("/{id}/journal", h.GetNodeJournal)
	r.With(authz.Require("nodes.read")).Get("/{id}/netstat", h.GetNodeNetstat)
	r.With(authz.Require("nodes.read")).Get("/{id}/firewall/rules", h.GetNodeFirewallRules)
	r.With(authz.Require("nodes.read")).Get("/{id}/firewall/options", h.GetNodeFirewallOptions)
	r.With(authz.Require("nodes.read")).Get("/{id}/firewall/log", h.GetNodeFirewallLog)
	r.With(authz.Require("nodes.read")).Get("/{id}/syslog", h.GetNodeSyslog)
	r.With(authz.Require("nodes.read")).Get("/{id}/qemu", h.GetNodeQemu)
	r.With(authz.Require("nodes.read")).Get("/{id}/qemu/{vmid}/config", h.GetVMConfig)
	r.With(authz.Require("nodes.execute")).Post("/{id}/qemu/{vmid}/vnc-session", h.CreateVMConsoleSession)
	r.With(authz.Require("nodes.read")).Get("/{id}/lxc", h.GetNodeLXC)
	r.With(authz.Require("nodes.execute")).Post("/{id}/vncshell", h.CreateNodeShellSession)
	r.With(authz.Require("nodes.read")).Get("/{id}/ssh", h.GetNodeSSHAccess)
	r.With(authz.Require("nodes.write")).Put("/{id}/ssh", h.UpdateNodeSSHAccess)
	r.With(authz.Require("nodes.delete")).Delete("/{id}/ssh", h.DeleteNodeSSHAccess)
	r.With(authz.Require("nodes.write")).Delete("/{id}/ssh/host-key", h.ForgetNodeSSHHostKey)
}

func (h *Handler) ListNodes(w http.ResponseWriter, r *http.Request) {
	connID := r.URL.Query().Get("connection_id")

	var nodes []Node
	var err error

	if connID != "" {
		nodes, err = h.service.GetNodesByConnection(r.Context(), connID)
	} else {
		nodes, err = h.service.GetAllNodes(r.Context())
	}

	if err != nil {
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	if nodes == nil {
		nodes = []Node{}
	}

	response.Success(w, nodes)
}

func (h *Handler) GetNodesMetrics(w http.ResponseWriter, r *http.Request) {
	nodes, err := h.service.GetNodeMetrics(r.Context())
	if err != nil {
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	if nodes == nil {
		nodes = []Node{}
	}

	response.Success(w, nodes)
}

func (h *Handler) GetNode(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	node, err := h.service.GetNode(r.Context(), id)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			response.Error(w, http.StatusNotFound, "Node not found")
			return
		}
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.Success(w, node)
}

func (h *Handler) GetNodesByConnection(w http.ResponseWriter, r *http.Request) {
	connID := chi.URLParam(r, "id")

	nodes, err := h.service.GetNodesByConnection(r.Context(), connID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	if nodes == nil {
		nodes = []Node{}
	}

	response.Success(w, nodes)
}

func (h *Handler) SyncNodesFromProxmox(w http.ResponseWriter, r *http.Request) {
	connID := chi.URLParam(r, "id")

	nodes, err := h.service.SyncNodesFromProxmox(r.Context(), connID)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			response.Error(w, http.StatusNotFound, "Connection not found")
			return
		}
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.Success(w, map[string]any{
		"message":     "Nodes synchronized successfully",
		"nodes_count": len(nodes),
		"nodes":       nodes,
	})
}

func (h *Handler) GetNodeDetails(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	result, err := h.service.GetNodeDetails(r.Context(), id)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			response.Error(w, http.StatusNotFound, "Node not found")
			return
		}
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.Success(w, result)
}

func (h *Handler) GetNodeServices(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	result, err := h.service.GetNodeServices(r.Context(), id)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			response.Error(w, http.StatusNotFound, "Node not found")
			return
		}
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.Success(w, result)
}

func (h *Handler) GetNodeTasks(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	result, err := h.service.GetNodeTasks(r.Context(), id)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			response.Error(w, http.StatusNotFound, "Node not found")
			return
		}
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.Success(w, result)
}

func (h *Handler) GetNodeTaskStatus(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	upid := chi.URLParam(r, "upid")

	result, err := h.service.GetNodeTaskStatus(r.Context(), id, upid)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			response.Error(w, http.StatusNotFound, "Node or task not found")
			return
		}
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.Success(w, result)
}

func (h *Handler) GetNodeDNS(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	result, err := h.service.GetNodeDNS(r.Context(), id)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			response.Error(w, http.StatusNotFound, "Node not found")
			return
		}
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.Success(w, result)
}

func (h *Handler) GetNodeTime(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	result, err := h.service.GetNodeTime(r.Context(), id)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			response.Error(w, http.StatusNotFound, "Node not found")
			return
		}
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.Success(w, result)
}

func (h *Handler) GetNodeStorage(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	result, err := h.service.GetNodeStorage(r.Context(), id)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			response.Error(w, http.StatusNotFound, "Node not found")
			return
		}
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.Success(w, result)
}

func (h *Handler) GetNodeStorageContent(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	storage := chi.URLParam(r, "storage")

	result, err := h.service.GetNodeStorageContent(r.Context(), id, storage)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			response.Error(w, http.StatusNotFound, "Node or storage not found")
			return
		}
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.Success(w, result)
}

func (h *Handler) GetNodeDisks(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	result, err := h.service.GetNodeDisks(r.Context(), id)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			response.Error(w, http.StatusNotFound, "Node not found")
			return
		}
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.Success(w, result)
}

func (h *Handler) GetNodeNetwork(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	result, err := h.service.GetNodeNetwork(r.Context(), id)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			response.Error(w, http.StatusNotFound, "Node not found")
			return
		}
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.Success(w, result)
}

func (h *Handler) GetNodeRRDData(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	timeframe := r.URL.Query().Get("timeframe")
	cf := r.URL.Query().Get("cf")

	result, err := h.service.GetNodeRRDData(r.Context(), id, timeframe, cf)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			response.Error(w, http.StatusNotFound, "Node not found")
			return
		}
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.Success(w, result)
}

func (h *Handler) GetNodeAptRepositories(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	result, err := h.service.GetNodeAptRepositories(r.Context(), id)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			response.Error(w, http.StatusNotFound, "Node not found")
			return
		}
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.Success(w, result)
}

func (h *Handler) GetNodeAptVersions(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	result, err := h.service.GetNodeAptVersions(r.Context(), id)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			response.Error(w, http.StatusNotFound, "Node not found")
			return
		}
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.Success(w, result)
}

func (h *Handler) GetNodeAptChangelog(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	packageName := r.URL.Query().Get("name")
	if packageName == "" {
		packageName = r.URL.Query().Get("package")
	}
	if packageName == "" {
		response.Error(w, http.StatusBadRequest, "Package name is required")
		return
	}

	result, err := h.service.GetNodeAptChangelog(r.Context(), id, packageName)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			response.Error(w, http.StatusNotFound, "Node not found")
			return
		}
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.Success(w, result)
}

func (h *Handler) GetNodeHardwarePCI(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	result, err := h.service.GetNodeHardwarePCI(r.Context(), id)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			response.Error(w, http.StatusNotFound, "Node not found")
			return
		}
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.Success(w, result)
}

func (h *Handler) GetNodeHardwareUSB(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	result, err := h.service.GetNodeHardwareUSB(r.Context(), id)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			response.Error(w, http.StatusNotFound, "Node not found")
			return
		}
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.Success(w, result)
}

func (h *Handler) GetNodeScanNFS(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	result, err := h.service.GetNodeScanNFS(r.Context(), id)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			response.Error(w, http.StatusNotFound, "Node not found")
			return
		}
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.Success(w, result)
}

func (h *Handler) GetNodeScanLVM(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	result, err := h.service.GetNodeScanLVM(r.Context(), id)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			response.Error(w, http.StatusNotFound, "Node not found")
			return
		}
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.Success(w, result)
}

func (h *Handler) GetNodeScanISCSI(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	result, err := h.service.GetNodeScanISCSI(r.Context(), id)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			response.Error(w, http.StatusNotFound, "Node not found")
			return
		}
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.Success(w, result)
}

func (h *Handler) GetNodeScanZFS(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	result, err := h.service.GetNodeScanZFS(r.Context(), id)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			response.Error(w, http.StatusNotFound, "Node not found")
			return
		}
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.Success(w, result)
}

func (h *Handler) GetNodeJournal(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	lines := r.URL.Query().Get("lines")
	if lines == "" {
		lines = "50"
	}

	result, err := h.service.GetNodeJournal(r.Context(), id, 50)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			response.Error(w, http.StatusNotFound, "Node not found")
			return
		}
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.Success(w, result)
}

func (h *Handler) GetNodeNetstat(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	result, err := h.service.GetNodeNetstat(r.Context(), id)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			response.Error(w, http.StatusNotFound, "Node not found")
			return
		}
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.Success(w, result)
}

func (h *Handler) GetNodeFirewallRules(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	result, err := h.service.GetNodeFirewallRules(r.Context(), id)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			response.Error(w, http.StatusNotFound, "Node not found")
			return
		}
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.Success(w, result)
}

func (h *Handler) GetNodeFirewallOptions(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	result, err := h.service.GetNodeFirewallOptions(r.Context(), id)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			response.Error(w, http.StatusNotFound, "Node not found")
			return
		}
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.Success(w, result)
}

func (h *Handler) GetNodeFirewallLog(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	result, err := h.service.GetNodeFirewallLog(r.Context(), id)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			response.Error(w, http.StatusNotFound, "Node not found")
			return
		}
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.Success(w, result)
}

func (h *Handler) GetNodeSyslog(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	lines := r.URL.Query().Get("lines")
	if lines == "" {
		lines = "50"
	}

	linesInt := 50
	fmt.Sscanf(lines, "%d", &linesInt)

	result, err := h.service.GetNodeSyslog(r.Context(), id, linesInt)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			response.Error(w, http.StatusNotFound, "Node not found")
			return
		}
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.Success(w, result)
}

func (h *Handler) GetNodeQemu(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	result, err := h.service.GetNodeQemu(r.Context(), id)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			response.Error(w, http.StatusNotFound, "Node not found")
			return
		}
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.Success(w, result)
}

func (h *Handler) GetNodeLXC(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	result, err := h.service.GetNodeLXC(r.Context(), id)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			response.Error(w, http.StatusNotFound, "Node not found")
			return
		}
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.Success(w, result)
}

func (h *Handler) GetVMConfig(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	vmidStr := chi.URLParam(r, "vmid")
	vmid, err := strconv.Atoi(vmidStr)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "Invalid VM ID")
		return
	}

	result, err := h.service.GetVMConfig(r.Context(), id, vmid)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			response.Error(w, http.StatusNotFound, "Node or VM not found")
			return
		}
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.Success(w, result)
}

func (h *Handler) CreateVMConsoleSession(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	vmidStr := chi.URLParam(r, "vmid")
	vmid, err := strconv.Atoi(vmidStr)
	if err != nil {
		response.Error(w, http.StatusBadRequest, "Invalid VM ID")
		return
	}

	start := time.Now()
	log.Printf("[INFO] vm console session requested node=%s vmid=%d", id, vmid)

	if _, err := h.service.GetNode(r.Context(), id); err != nil {
		if strings.Contains(err.Error(), "not found") {
			response.Error(w, http.StatusNotFound, "Node not found")
			return
		}
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	userID := requestUserID(r)
	if userID == "" {
		response.Error(w, http.StatusUnauthorized, "Authentication required")
		return
	}

	session, err := h.service.CreateVMConsoleSession(r.Context(), id, vmid, userID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	log.Printf("[INFO] vm console session created node=%s vmid=%d elapsed=%s", id, vmid, time.Since(start).Truncate(time.Millisecond))

	response.Success(w, session)
}

func (h *Handler) VMConsoleWebSocket(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	vmidStr := chi.URLParam(r, "vmid")
	vmid, err := strconv.Atoi(vmidStr)
	if err != nil {
		http.Error(w, "invalid VM ID", http.StatusBadRequest)
		return
	}

	start := time.Now()
	log.Printf("[INFO] vm console websocket requested node=%s vmid=%d", id, vmid)

	ticket, err := h.service.wsTickets.consume(wsTicketFromRequest(r), wsTicketVMConsole, requestUserID(r))
	if err != nil {
		log.Printf("[WARN] vm console websocket ticket rejected node=%s vmid=%d err=%v", id, vmid, err)
		http.Error(w, "invalid ticket", http.StatusUnauthorized)
		return
	}

	if ticket.nodeID != id || ticket.vmid != vmid {
		log.Printf("[WARN] vm console websocket ticket scope mismatch node=%s vmid=%d ticket_node=%s ticket_vmid=%d", id, vmid, ticket.nodeID, ticket.vmid)
		http.Error(w, "invalid ticket scope", http.StatusForbidden)
		return
	}

	if ticket.vncPort == 0 || ticket.vncTicket == "" {
		log.Printf("[WARN] vm console websocket ticket missing vnc proxy data node=%s vmid=%d", id, vmid)
		http.Error(w, "invalid ticket", http.StatusUnauthorized)
		return
	}

	client, node, err := h.service.createProxmoxClient(r.Context(), id)
	if err != nil {
		log.Printf("[ERROR] vm console websocket proxmox client failed node=%s vmid=%d err=%v", id, vmid, err)
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	pveNode, err := client.Client.Node(r.Context(), node.NodeName)
	if err != nil {
		log.Printf("[ERROR] vm console websocket node lookup failed node=%s vmid=%d proxmox_node=%s err=%v", id, vmid, node.NodeName, err)
		http.Error(w, fmt.Sprintf("failed to get node: %v", err), http.StatusInternalServerError)
		return
	}

	vm, err := pveNode.VirtualMachine(r.Context(), vmid)
	if err != nil {
		log.Printf("[ERROR] vm console websocket vm lookup failed node=%s vmid=%d proxmox_node=%s err=%v", id, vmid, node.NodeName, err)
		http.Error(w, fmt.Sprintf("failed to get VM: %v", err), http.StatusInternalServerError)
		return
	}

	vnc := &gp.VNC{
		Port:     gp.StringOrInt(ticket.vncPort),
		Ticket:   ticket.vncTicket,
		User:     ticket.vncUser,
		Password: ticket.vncPassword,
	}
	log.Printf("[INFO] vm console websocket using vnc proxy node=%s vmid=%d proxmox_node=%s port=%v password=%t", id, vmid, node.NodeName, vnc.Port, vnc.Password != "")
	upgrader := websocket.Upgrader{
		CheckOrigin:  h.originAllowed,
		Subprotocols: []string{WSSubprotocol},
	}

	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("[ERROR] vm console websocket browser upgrade failed node=%s vmid=%d err=%v", id, vmid, err)
		return
	}
	log.Printf("[INFO] vm console websocket browser connected node=%s vmid=%d", id, vmid)
	defer func() {
		_ = conn.Close()
	}()

	log.Printf("[INFO] vm console websocket connecting proxmox websocket node=%s vmid=%d proxmox_node=%s", id, vmid, node.NodeName)
	type vncSocketResult struct {
		send    chan []byte
		recv    chan []byte
		errs    chan error
		closeFn func() error
		err     error
	}

	resultCh := make(chan vncSocketResult, 1)
	go func() {
		send, recv, errs, closeFn, err := vm.VNCWebSocket(vnc)
		resultCh <- vncSocketResult{
			send:    send,
			recv:    recv,
			errs:    errs,
			closeFn: closeFn,
			err:     err,
		}
	}()

	var (
		send    chan []byte
		recv    chan []byte
		errs    chan error
		closeFn func() error
	)

	select {
	case result := <-resultCh:
		if result.err != nil {
			log.Printf("[ERROR] vm console websocket proxmox websocket failed node=%s vmid=%d proxmox_node=%s err=%v", id, vmid, node.NodeName, result.err)
			return
		}
		send = result.send
		recv = result.recv
		errs = result.errs
		closeFn = result.closeFn
	case <-time.After(20 * time.Second):
		log.Printf("[ERROR] vm console websocket proxmox websocket timed out node=%s vmid=%d proxmox_node=%s", id, vmid, node.NodeName)
		return
	case <-r.Context().Done():
		log.Printf("[INFO] vm console websocket request context done while dialing proxmox node=%s vmid=%d err=%v", id, vmid, r.Context().Err())
		return
	}
	log.Printf("[INFO] vm console websocket proxmox websocket connected node=%s vmid=%d proxmox_node=%s elapsed=%s", id, vmid, node.NodeName, time.Since(start).Truncate(time.Millisecond))
	defer func() {
		_ = closeFn()
	}()

	done := make(chan struct{})
	browserClosed := make(chan struct{})
	defer close(done)

	var browserMessageLogged bool
	var proxmoxMessageLogged bool

	go func() {
		defer close(browserClosed)
		for {
			messageType, message, err := conn.ReadMessage()
			if err != nil {
				log.Printf("[DEBUG] vm console websocket browser read ended node=%s vmid=%d err=%v", id, vmid, err)
				return
			}
			if messageType != websocket.BinaryMessage && messageType != websocket.TextMessage {
				continue
			}
			if !browserMessageLogged {
				log.Printf("[DEBUG] vm console websocket first browser message node=%s vmid=%d bytes=%d type=%d", id, vmid, len(message), messageType)
				browserMessageLogged = true
			}
			select {
			case send <- message:
			case <-done:
				return
			}
		}
	}()

	for {
		select {
		case msg, ok := <-recv:
			if !ok {
				log.Printf("[WARN] vm console websocket proxmox recv closed node=%s vmid=%d", id, vmid)
				return
			}
			if !proxmoxMessageLogged {
				log.Printf("[DEBUG] vm console websocket first proxmox message node=%s vmid=%d bytes=%d", id, vmid, len(msg))
				proxmoxMessageLogged = true
			}
			if err := conn.WriteMessage(websocket.BinaryMessage, msg); err != nil {
				log.Printf("[WARN] vm console websocket browser write failed node=%s vmid=%d err=%v", id, vmid, err)
				return
			}
		case err, ok := <-errs:
			if ok && err != nil {
				log.Printf("[WARN] vm console websocket proxmox error node=%s vmid=%d err=%v", id, vmid, err)
				return
			}
			return
		case <-browserClosed:
			log.Printf("[INFO] vm console websocket browser closed node=%s vmid=%d", id, vmid)
			return
		case <-r.Context().Done():
			log.Printf("[INFO] vm console websocket request context done node=%s vmid=%d err=%v", id, vmid, r.Context().Err())
			return
		}
	}
}

func (h *Handler) GetNodeSSHAccess(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	result, err := h.service.GetSSHAccess(r.Context(), id)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			response.Error(w, http.StatusNotFound, "Node not found")
			return
		}
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.Success(w, result)
}

func (h *Handler) UpdateNodeSSHAccess(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	var req UpdateSSHAccessRequest
	if err := decodeJSON(r, &req); err != nil {
		response.Error(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	result, err := h.service.SaveSSHAccess(r.Context(), id, &req)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			response.Error(w, http.StatusNotFound, "Node not found")
			return
		}
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}

	response.Success(w, result)
}

func (h *Handler) DeleteNodeSSHAccess(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	if err := h.service.DeleteSSHAccess(r.Context(), id); err != nil {
		if strings.Contains(err.Error(), "not found") {
			response.Error(w, http.StatusNotFound, "Node not found")
			return
		}
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.SuccessMessage(w, "SSH access deleted successfully")
}

func decodeJSON(r *http.Request, v any) error {
	return json.NewDecoder(r.Body).Decode(v)
}

func (h *Handler) ForgetNodeSSHHostKey(w http.ResponseWriter, r *http.Request) {
	if err := h.service.ForgetSSHHostKey(r.Context(), chi.URLParam(r, "id")); err != nil {
		if strings.Contains(err.Error(), "not found") {
			response.Error(w, http.StatusNotFound, err.Error())
			return
		}
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}
	response.SuccessMessage(w, "Chave do host esquecida; a próxima conexão vai registrar a chave apresentada")
}
