package pveactions

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/h4k4ri/astronomican/backend/internal/modules/nodes"
	"github.com/h4k4ri/astronomican/backend/internal/modules/proxmox"
	"github.com/h4k4ri/astronomican/backend/internal/shared/audit"
	"github.com/h4k4ri/astronomican/backend/internal/shared/authctx"
	"github.com/h4k4ri/astronomican/backend/internal/shared/authz"
	"github.com/h4k4ri/astronomican/backend/internal/shared/pveread"
	"github.com/h4k4ri/astronomican/backend/internal/shared/response"
	"github.com/h4k4ri/astronomican/backend/internal/shared/security"
)

var errNotFound = errors.New("not found")

// Target is a resolved connection with decrypted credentials.
type Target struct {
	Conn   *proxmox.Connection
	Secret string
}

// Reader is the read surface (pveread.Client).
type Reader interface {
	GetWithParams(ctx context.Context, path string, params any, v any) error
	Get(ctx context.Context, path string, v any) error
}

type Handler struct {
	engine    *Engine
	conns     *proxmox.Repository
	nodes     *nodes.Repository
	enc       *security.Encryption
	audit     *audit.Store
	timeout   time.Duration
	newWriter func(t *Target) (Executor, error)
	newReader func(t *Target) (Reader, error)
}

func NewHandler(conns *proxmox.Repository, nodesRepo *nodes.Repository, enc *security.Encryption, auditStore *audit.Store, timeout time.Duration) *Handler {
	h := &Handler{conns: conns, nodes: nodesRepo, enc: enc, audit: auditStore, timeout: timeout}
	h.engine = NewEngine(hasPermission, auditStore)
	h.newWriter = func(t *Target) (Executor, error) {
		return proxmox.NewWriteClient(t.Conn.APIURL, t.Conn.TokenID, t.Secret, t.Conn.Fingerprint, h.timeout)
	}
	h.newReader = func(t *Target) (Reader, error) {
		return pveread.New(t.Conn.APIURL, t.Conn.TokenID, t.Secret, t.Conn.Fingerprint, h.timeout)
	}
	return h
}

func hasPermission(ctx context.Context, userID, perm string) (bool, error) {
	az := authz.Default()
	if az == nil {
		return false, nil
	}
	return az.HasAny(ctx, userID, perm)
}

// RegisterConnectionRoutes mounts under /proxmox.
func (h *Handler) RegisterConnectionRoutes(r chi.Router) {
	r.Get("/actions", h.Catalog)
	r.With(authz.Require("connections.read")).Post("/connections/{id}/actions/{key}", h.RunOnConnection)
	r.With(authz.Require("connections.read")).Get("/connections/{id}/read", h.ReadOnConnection)
}

// RegisterNodeRoutes mounts under /nodes.
func (h *Handler) RegisterNodeRoutes(r chi.Router) {
	r.With(authz.Require("nodes.read")).Post("/{id}/actions/{key}", h.RunOnNode)
	r.With(authz.Require("nodes.read")).Get("/{id}/read", h.ReadOnNode)
}

// RegisterAuditRoutes mounts under /audit.
func (h *Handler) RegisterAuditRoutes(r chi.Router) {
	r.With(authz.Require("audit.read")).Get("/", h.ListAudit)
}

func userID(r *http.Request) string {
	if c, err := authctx.GetClaimsFromContext(r.Context()); err == nil {
		return c.GetUserID()
	}
	return ""
}

func (h *Handler) resolveConnection(ctx context.Context, id string) (*Target, error) {
	conn, err := h.conns.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if conn == nil || !conn.IsActive {
		return nil, errNotFound
	}
	secret, err := h.enc.Decrypt(conn.TokenSecretEncrypted)
	if err != nil {
		return nil, err
	}
	return &Target{Conn: conn, Secret: secret}, nil
}

func (h *Handler) resolveNode(ctx context.Context, id string) (*nodes.Node, *Target, error) {
	node, err := h.nodes.GetByID(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	if node == nil {
		return nil, nil, errNotFound
	}
	t, err := h.resolveConnection(ctx, node.ProxmoxConnectionID)
	return node, t, err
}

type catalogEntry struct {
	*Action
	Allowed bool `json:"allowed"`
}

// Catalog lists every action with whether the caller may run it, so the UI
// shows only what the user can do.
func (h *Handler) Catalog(w http.ResponseWriter, r *http.Request) {
	uid := userID(r)
	actions := All()
	out := make([]catalogEntry, 0, len(actions))
	for _, a := range actions {
		ok, _ := hasPermission(r.Context(), uid, a.Permission)
		out = append(out, catalogEntry{Action: a, Allowed: ok})
	}
	response.Success(w, out)
}

func decodeRequest(w http.ResponseWriter, r *http.Request) (Request, error) {
	var req Request
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return req, invalid("corpo da requisição inválido")
	}
	if req.Path == nil {
		req.Path = map[string]any{}
	}
	return req, nil
}

func (h *Handler) run(w http.ResponseWriter, r *http.Request, t *Target, req Request) {
	a, ok := Get(chi.URLParam(r, "key"))
	if !ok {
		response.Error(w, http.StatusNotFound, "ação desconhecida")
		return
	}
	client, err := h.newWriter(t)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}
	res, err := h.engine.Execute(r.Context(), Identity{UserID: userID(r), ClientIP: security.ClientIP(r)}, t.Conn.ID, client, a, req)
	if err != nil {
		writeError(w, err)
		return
	}
	response.Success(w, res)
}

func writeError(w http.ResponseWriter, err error) {
	var ve *ValidationError
	switch {
	case errors.As(err, &ve), errors.Is(err, ErrConfirmationRequired):
		response.Error(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, ErrForbidden):
		response.Error(w, http.StatusForbidden, err.Error())
	case errors.Is(err, errNotFound):
		response.Error(w, http.StatusNotFound, "conexão ou nó não encontrado")
	default:
		// Errors from Proxmox itself (validation, permissions, task refusal).
		response.Error(w, http.StatusBadGateway, err.Error())
	}
}

func (h *Handler) RunOnConnection(w http.ResponseWriter, r *http.Request) {
	req, err := decodeRequest(w, r)
	if err != nil {
		writeError(w, err)
		return
	}
	t, err := h.resolveConnection(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, err)
		return
	}
	h.run(w, r, t, req)
}

func (h *Handler) RunOnNode(w http.ResponseWriter, r *http.Request) {
	req, err := decodeRequest(w, r)
	if err != nil {
		writeError(w, err)
		return
	}
	node, t, err := h.resolveNode(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, err)
		return
	}
	if v, ok := req.Path["node"]; ok && v != node.NodeName {
		writeError(w, invalid("o nó é definido pela rota e não pode ser alterado"))
		return
	}
	req.Path["node"] = node.NodeName
	h.run(w, r, t, req)
}

func queryParams(r *http.Request) map[string]string {
	params := map[string]string{}
	for k, v := range r.URL.Query() {
		if k == "path" || len(v) == 0 {
			continue
		}
		params[k] = v[0]
	}
	return params
}

func (h *Handler) read(w http.ResponseWriter, r *http.Request, t *Target, path string) {
	path, err := ValidateReadPath(path)
	if err != nil {
		writeError(w, err)
		return
	}
	params := queryParams(r)
	if err := ValidateReadParams(params); err != nil {
		writeError(w, err)
		return
	}
	perm := ReadPermission(path)
	ok, err := hasPermission(r.Context(), userID(r), perm)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "Failed to verify permissions")
		return
	}
	if !ok {
		response.Error(w, http.StatusForbidden, "Permission denied: requer "+perm)
		return
	}
	client, err := h.newReader(t)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}
	var out any
	if len(params) > 0 {
		err = client.GetWithParams(r.Context(), path, params, &out)
	} else {
		err = client.Get(r.Context(), path, &out)
	}
	if err != nil {
		response.Error(w, http.StatusBadGateway, security.ExplainPVETLSError(err).Error())
		return
	}
	response.Success(w, out)
}

func (h *Handler) ReadOnConnection(w http.ResponseWriter, r *http.Request) {
	t, err := h.resolveConnection(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, err)
		return
	}
	h.read(w, r, t, r.URL.Query().Get("path"))
}

func (h *Handler) ReadOnNode(w http.ResponseWriter, r *http.Request) {
	node, t, err := h.resolveNode(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, err)
		return
	}
	path, err := NodePath(node.NodeName, r.URL.Query().Get("path"))
	if err != nil {
		writeError(w, invalid("%v", err))
		return
	}
	h.read(w, r, t, path)
}

func (h *Handler) ListAudit(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))
	entries, total, err := h.audit.List(r.Context(), audit.Filter{
		Kind: q.Get("kind"), Action: q.Get("action"), UserID: q.Get("user_id"), Limit: limit, Offset: offset,
	})
	if err != nil {
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}
	response.Success(w, map[string]any{"entries": entries, "total": total})
}
