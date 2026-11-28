package proxmox

import (
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/h4k4ri/astronomican/backend/internal/shared/authz"
	"github.com/h4k4ri/astronomican/backend/internal/shared/response"
	"github.com/h4k4ri/astronomican/backend/internal/shared/security"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) RegisterRoutes(r chi.Router) {
	r.With(authz.Require("connections.read")).Get("/connections", h.ListConnections)
	r.With(authz.Require("connections.write")).Post("/connections", h.CreateConnection)
	r.With(authz.Require("connections.read")).Get("/connections/{id}", h.GetConnection)
	r.With(authz.Require("connections.read")).Get("/connections/{id}/cluster", h.GetConnectionCluster)
	r.With(authz.Require("connections.read")).Get("/connections/{id}/cluster/catalog", h.GetConnectionClusterCatalog)
	r.With(authz.Require("connections.read")).Get("/connections/{id}/cluster/endpoint", h.GetConnectionClusterEndpoint)
	r.With(authz.Require("connections.write")).Put("/connections/{id}", h.UpdateConnection)
	r.With(authz.Require("connections.delete")).Delete("/connections/{id}", h.DeleteConnection)
	r.With(authz.Require("connections.execute")).Post("/connections/{id}/test", h.TestConnection)
	r.With(authz.Require("connections.execute")).Post("/connections/{id}/sync-nodes", h.SyncNodes)
	r.With(authz.Require("executions.read")).Get("/executions", h.ListSyncExecutions)
	r.With(authz.Require("connections.write")).Post("/fingerprint", h.FetchFingerprint)
}

// FetchFingerprint reads the TLS certificate an API URL presents so the user
// can confirm it (against `pvenode cert info`) and pin it on the connection.
func (h *Handler) FetchFingerprint(w http.ResponseWriter, r *http.Request) {
	var req struct {
		APIURL string `json:"api_url"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	u, err := url.Parse(strings.TrimSpace(req.APIURL))
	if err != nil || u.Scheme != "https" || u.Hostname() == "" {
		response.Error(w, http.StatusBadRequest, "api_url must be https://host[:port]")
		return
	}
	port := u.Port()
	if port == "" {
		port = "443"
	}
	cert, err := security.FetchPeerCertificate(r.Context(), net.JoinHostPort(u.Hostname(), port), u.Hostname())
	if err != nil {
		response.Error(w, http.StatusBadGateway, err.Error())
		return
	}
	response.Success(w, cert)
}

func (h *Handler) ListConnections(w http.ResponseWriter, r *http.Request) {
	connections, err := h.service.GetAllConnections(r.Context())
	if err != nil {
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.Success(w, connections)
}

func (h *Handler) CreateConnection(w http.ResponseWriter, r *http.Request) {
	var req CreateConnectionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	if req.Name == "" {
		response.Error(w, http.StatusBadRequest, "name is required")
		return
	}
	if req.APIURL == "" {
		response.Error(w, http.StatusBadRequest, "api_url is required")
		return
	}
	if req.TokenID == "" {
		response.Error(w, http.StatusBadRequest, "token_id is required")
		return
	}
	if req.TokenSecret == "" {
		response.Error(w, http.StatusBadRequest, "token_secret is required")
		return
	}

	conn, err := h.service.CreateConnection(r.Context(), &req)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.Created(w, conn)
}

func (h *Handler) GetConnection(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	conn, err := h.service.GetConnection(r.Context(), id)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			response.Error(w, http.StatusNotFound, "Connection not found")
			return
		}
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.Success(w, conn)
}

func (h *Handler) UpdateConnection(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	var req UpdateConnectionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	conn, err := h.service.UpdateConnection(r.Context(), id, &req)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			response.Error(w, http.StatusNotFound, "Connection not found")
			return
		}
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.Success(w, conn)
}

func (h *Handler) DeleteConnection(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	err := h.service.DeleteConnection(r.Context(), id)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			response.Error(w, http.StatusNotFound, "Connection not found")
			return
		}
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.SuccessMessage(w, "Connection deleted successfully")
}

func (h *Handler) TestConnection(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	result, err := h.service.TestConnection(r.Context(), id)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			response.Error(w, http.StatusNotFound, "Connection not found")
			return
		}
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.Success(w, result)
}

func (h *Handler) SyncNodes(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	result, err := h.service.SyncNodes(r.Context(), id)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			response.Error(w, http.StatusNotFound, "Connection not found")
			return
		}
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.Success(w, result)
}

func (h *Handler) GetConnectionCluster(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	result, err := h.service.GetClusterOverview(r.Context(), id)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			response.Error(w, http.StatusNotFound, "Connection not found")
			return
		}
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.Success(w, result)
}

func (h *Handler) GetConnectionClusterCatalog(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	result, err := h.service.GetClusterCatalog(r.Context(), id)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			response.Error(w, http.StatusNotFound, "Connection not found")
			return
		}
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.Success(w, result)
}

func (h *Handler) GetConnectionClusterEndpoint(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	name := r.URL.Query().Get("name")

	result, err := h.service.GetClusterEndpoint(r.Context(), id, name)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			response.Error(w, http.StatusNotFound, err.Error())
			return
		}
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.Success(w, result)
}

func (h *Handler) ListSyncExecutions(w http.ResponseWriter, r *http.Request) {
	limit := 50
	offset := 0

	executions, total, err := h.service.GetSyncExecutions(r.Context(), limit, offset)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.Success(w, SyncExecutionsResponse{
		Executions: executions,
		Total:      total,
	})
}
