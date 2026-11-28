package pbsactions

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/h4k4ri/astronomican/backend/internal/modules/pbs"
	"github.com/h4k4ri/astronomican/backend/internal/shared/audit"
	"github.com/h4k4ri/astronomican/backend/internal/shared/authctx"
	"github.com/h4k4ri/astronomican/backend/internal/shared/authz"
	"github.com/h4k4ri/astronomican/backend/internal/shared/response"
	"github.com/h4k4ri/astronomican/backend/internal/shared/security"
)

// Resolver loads a PBS connection with decrypted credentials (pbs.Service).
type Resolver interface {
	Resolve(ctx context.Context, id string, includeInactive bool) (*pbs.Connection, pbs.Credentials, error)
}

// Reader is the read surface (pbs.ReadClient).
type Reader interface {
	Get(ctx context.Context, path string, v any) error
	GetWithParams(ctx context.Context, path string, params map[string]string, v any) error
}

type Handler struct {
	engine    *Engine
	conns     Resolver
	can       PermissionChecker
	timeout   time.Duration
	newWriter func(c pbs.Credentials) (Executor, error)
	newReader func(c pbs.Credentials) (Reader, error)
}

func NewHandler(conns Resolver, recorder audit.Recorder, timeout time.Duration) *Handler {
	h := &Handler{conns: conns, can: hasPermission, timeout: timeout}
	h.engine = NewEngine(hasPermission, recorder)
	h.newWriter = func(c pbs.Credentials) (Executor, error) { return pbs.NewWriteClient(c, h.timeout) }
	h.newReader = func(c pbs.Credentials) (Reader, error) { return pbs.NewReadClient(c, h.timeout) }
	return h
}

func hasPermission(ctx context.Context, userID, perm string) (bool, error) {
	az := authz.Default()
	if az == nil {
		return false, nil
	}
	return az.HasAny(ctx, userID, perm)
}

// RegisterRoutes mounts the action engine, generic read and catalogs under
// /pbs. Every route also requires pbs.connections.read.
func (h *Handler) RegisterRoutes(r chi.Router) {
	r.With(authz.Require("pbs.connections.read")).Get("/actions", h.Catalog)
	r.With(authz.Require("pbs.connections.read")).Get("/reads", h.ReadCatalog)
	r.With(authz.Require("pbs.connections.read")).Post("/connections/{id}/actions/{key}", h.Run)
	r.With(authz.Require("pbs.connections.read")).Get("/connections/{id}/read", h.Read)
	r.With(authz.Require("pbs.connections.read")).Post("/connections/{id}/tasks/wait", h.WaitTask)
}

func userID(r *http.Request) string {
	if c, err := authctx.GetClaimsFromContext(r.Context()); err == nil {
		return c.GetUserID()
	}
	return ""
}

type catalogEntry struct {
	*Action
	Allowed bool `json:"allowed"`
}

// Catalog lists every action with whether the caller may run it.
func (h *Handler) Catalog(w http.ResponseWriter, r *http.Request) {
	uid := userID(r)
	actions := All()
	out := make([]catalogEntry, 0, len(actions))
	for _, a := range actions {
		ok, _ := h.can(r.Context(), uid, a.Permission)
		out = append(out, catalogEntry{Action: a, Allowed: ok})
	}
	response.Success(w, out)
}

type readEntry struct {
	ReadEndpoint
	Allowed bool `json:"allowed"`
}

// ReadCatalog lists every readable PBS path and the excluded endpoints.
func (h *Handler) ReadCatalog(w http.ResponseWriter, r *http.Request) {
	uid := userID(r)
	reads := make([]readEntry, 0, len(ReadEndpoints))
	for _, e := range ReadEndpoints {
		ok, _ := h.can(r.Context(), uid, e.Permission)
		reads = append(reads, readEntry{ReadEndpoint: e, Allowed: ok})
	}
	response.Success(w, map[string]any{"reads": reads, "excluded": Excluded})
}

func writeError(w http.ResponseWriter, err error) {
	var ve *ValidationError
	var pve *pbs.ValidationError
	switch {
	case errors.As(err, &ve), errors.As(err, &pve), errors.Is(err, ErrConfirmationRequired):
		response.Error(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, ErrForbidden):
		response.Error(w, http.StatusForbidden, err.Error())
	case errors.Is(err, pbs.ErrNotFound):
		response.Error(w, http.StatusNotFound, "conexão PBS não encontrada")
	default:
		// Errors from PBS itself (validation, permissions, task refusal).
		response.Error(w, http.StatusBadGateway, err.Error())
	}
}

func (h *Handler) Run(w http.ResponseWriter, r *http.Request) {
	a, ok := Get(chi.URLParam(r, "key"))
	if !ok {
		response.Error(w, http.StatusNotFound, "ação desconhecida")
		return
	}
	var req Request
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, invalid("corpo da requisição inválido"))
		return
	}
	if req.Path == nil {
		req.Path = map[string]any{}
	}
	conn, creds, err := h.conns.Resolve(r.Context(), chi.URLParam(r, "id"), false)
	if err != nil {
		writeError(w, err)
		return
	}
	client, err := h.newWriter(creds)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}
	res, err := h.engine.Execute(r.Context(), Identity{UserID: userID(r), ClientIP: security.ClientIP(r)}, conn.ID, client, a, req)
	if err != nil {
		writeError(w, err)
		return
	}
	response.Success(w, res)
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

// Read is the generic GET: any non-excluded PBS path, gated by the area
// read permission.
func (h *Handler) Read(w http.ResponseWriter, r *http.Request) {
	path, err := ValidateReadPath(r.URL.Query().Get("path"))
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
	ok, err := h.can(r.Context(), userID(r), perm)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "Failed to verify permissions")
		return
	}
	if !ok {
		response.Error(w, http.StatusForbidden, "Permission denied: requer "+perm)
		return
	}
	_, creds, err := h.conns.Resolve(r.Context(), chi.URLParam(r, "id"), false)
	if err != nil {
		writeError(w, err)
		return
	}
	client, err := h.newReader(creds)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}
	var out any
	if len(params) > 0 {
		err = client.GetWithParams(r.Context(), EscapePath(path), params, &out)
	} else {
		err = client.Get(r.Context(), EscapePath(path), &out)
	}
	if err != nil {
		response.Error(w, http.StatusBadGateway, err.Error())
		return
	}
	response.Success(w, out)
}

// WaitTask blocks until a PBS task finishes (or timeout_seconds, max 300).
func (h *Handler) WaitTask(w http.ResponseWriter, r *http.Request) {
	var req struct {
		UPID           string `json:"upid"`
		TimeoutSeconds int    `json:"timeout_seconds"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<12)
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || !pathParamPatterns["upid"].MatchString(req.UPID) {
		writeError(w, invalid("upid inválido"))
		return
	}
	node := pbs.NodeFromUPID(req.UPID)
	if !pathParamPatterns["node"].MatchString(node) {
		writeError(w, invalid("upid inválido"))
		return
	}
	if ok, _ := h.can(r.Context(), userID(r), "pbs.node.read"); !ok {
		response.Error(w, http.StatusForbidden, "Permission denied: requer pbs.node.read")
		return
	}
	_, creds, err := h.conns.Resolve(r.Context(), chi.URLParam(r, "id"), false)
	if err != nil {
		writeError(w, err)
		return
	}
	client, err := h.newReader(creds)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}
	timeout := time.Duration(req.TimeoutSeconds) * time.Second
	if timeout <= 0 || timeout > 5*time.Minute {
		timeout = 60 * time.Second
	}
	status, err := pbs.WaitTask(r.Context(), client, node, req.UPID, time.Second, timeout)
	out := map[string]any{"status": status, "done": err == nil || errors.Is(err, pbs.ErrTaskFailed)}
	if err != nil {
		out["error"] = err.Error()
	}
	response.Success(w, out)
}
