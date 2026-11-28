// Package mcpadmin exposes MCP administration (tokens, connections, audit) to
// the Astronomican UI. Users with mcp.read manage their own tokens; mcp.write
// manages everyone's, enables connections and reads the MCP audit log.
package mcpadmin

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/h4k4ri/astronomican/backend/internal/mcp"
	"github.com/h4k4ri/astronomican/backend/internal/shared/authctx"
	"github.com/h4k4ri/astronomican/backend/internal/shared/authz"
	"github.com/h4k4ri/astronomican/backend/internal/shared/pveread"
	"github.com/h4k4ri/astronomican/backend/internal/shared/response"
)

type Handler struct {
	store *mcp.Store
	// verify checks that a candidate PVE token holds audit-only privileges.
	verify func(ctx context.Context, apiURL, fingerprint, tokenID, secret string) error
}

func NewHandler(store *mcp.Store) *Handler {
	return &Handler{store: store, verify: verifyAuditToken}
}

func verifyAuditToken(ctx context.Context, apiURL, fingerprint, tokenID, secret string) error {
	c, err := pveread.New(apiURL, tokenID, secret, fingerprint, 15*time.Second)
	if err != nil {
		return err
	}
	return mcp.CheckReadOnlyToken(ctx, c)
}

func (h *Handler) RegisterRoutes(r chi.Router) {
	r.With(authz.Require("mcp.read", "mcp.write")).Get("/tokens", h.ListTokens)
	r.With(authz.Require("mcp.read", "mcp.write")).Post("/tokens", h.CreateToken)
	r.With(authz.Require("mcp.read", "mcp.write")).Delete("/tokens/{id}", h.RevokeToken)
	r.With(authz.Require("mcp.write")).Get("/connections", h.ListConnections)
	r.With(authz.Require("mcp.write")).Put("/connections/{id}", h.EnableConnection)
	r.With(authz.Require("mcp.write")).Delete("/connections/{id}", h.DisableConnection)
	r.With(authz.Require("mcp.write")).Get("/audit", h.ListAudit)
}

func userID(r *http.Request) string {
	if c, err := authctx.GetClaimsFromContext(r.Context()); err == nil {
		return c.GetUserID()
	}
	return ""
}

// scopeUser returns "" when the caller may see every token (mcp.write),
// otherwise their own user id.
func scopeUser(r *http.Request) string {
	uid := userID(r)
	if az := authz.Default(); az != nil {
		if ok, _ := az.HasAny(r.Context(), uid, "mcp.write"); ok {
			return ""
		}
	}
	return uid
}

func (h *Handler) ListTokens(w http.ResponseWriter, r *http.Request) {
	tokens, err := h.store.ListTokensFiltered(r.Context(), mcp.TokenFilter{UserID: scopeUser(r)})
	if err != nil {
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}
	response.Success(w, tokens)
}

func (h *Handler) CreateToken(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name    string `json:"name"`
		TTLDays int    `json:"ttl_days"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" || len(req.Name) > 120 {
		response.Error(w, http.StatusBadRequest, "name é obrigatório (até 120 caracteres)")
		return
	}
	if req.TTLDays <= 0 {
		req.TTLDays = 30
	}
	if req.TTLDays > 365 {
		response.Error(w, http.StatusBadRequest, "ttl_days máximo é 365")
		return
	}
	// The MCP server requires mcp.read at use time; refuse to mint a token
	// that could never be used.
	if az := authz.Default(); az != nil {
		if ok, _ := az.HasAny(r.Context(), userID(r), mcp.MCPPermission); !ok {
			response.Error(w, http.StatusForbidden, "é preciso a permissão mcp.read para usar tokens MCP")
			return
		}
	}
	token, info, err := h.store.CreateTokenForUser(r.Context(), userID(r), req.Name, time.Duration(req.TTLDays)*24*time.Hour)
	if err != nil {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	// The plaintext is returned exactly once.
	response.Created(w, map[string]any{"token": token, "info": info})
}

func (h *Handler) RevokeToken(w http.ResponseWriter, r *http.Request) {
	if err := h.store.RevokeTokenOwnedBy(r.Context(), chi.URLParam(r, "id"), scopeUser(r)); err != nil {
		response.Error(w, http.StatusNotFound, err.Error())
		return
	}
	response.SuccessMessage(w, "Token revogado")
}

func (h *Handler) ListConnections(w http.ResponseWriter, r *http.Request) {
	conns, err := h.store.ListConnectionStatus(r.Context())
	if err != nil {
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}
	response.Success(w, conns)
}

func (h *Handler) EnableConnection(w http.ResponseWriter, r *http.Request) {
	var req struct {
		TokenID     string `json:"token_id"`
		TokenSecret string `json:"token_secret"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	req.TokenID, req.TokenSecret = strings.TrimSpace(req.TokenID), strings.TrimSpace(req.TokenSecret)
	if !strings.Contains(req.TokenID, "!") || req.TokenSecret == "" {
		response.Error(w, http.StatusBadRequest, "token_id (usuario@realm!nome) e token_secret são obrigatórios")
		return
	}
	id := chi.URLParam(r, "id")
	apiURL, fingerprint, err := h.store.ConnectionEndpoint(r.Context(), id)
	if errors.Is(err, mcp.ErrConnectionNotFound) {
		response.Error(w, http.StatusNotFound, "conexão não encontrada")
		return
	}
	if err != nil {
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := h.verify(r.Context(), apiURL, fingerprint, req.TokenID, req.TokenSecret); err != nil {
		status := http.StatusBadGateway
		if errors.Is(err, mcp.ErrTokenNotReadOnly) {
			status = http.StatusBadRequest
		}
		response.Error(w, status, "token recusado: "+err.Error())
		return
	}
	if err := h.store.EnableConnection(r.Context(), id, req.TokenID, req.TokenSecret); err != nil {
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}
	response.SuccessMessage(w, "Conexão exposta ao MCP com token somente-leitura verificado")
}

func (h *Handler) DisableConnection(w http.ResponseWriter, r *http.Request) {
	if err := h.store.DisableConnection(r.Context(), chi.URLParam(r, "id")); err != nil {
		response.Error(w, http.StatusNotFound, err.Error())
		return
	}
	response.SuccessMessage(w, "Conexão removida do MCP")
}

func (h *Handler) ListAudit(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	rows, total, err := h.store.ListAudit(r.Context(), limit, offset)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}
	response.Success(w, map[string]any{"entries": rows, "total": total})
}
