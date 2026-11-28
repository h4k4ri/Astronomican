package integrations

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/h4k4ri/astronomican/backend/internal/modules/auth"
	"github.com/h4k4ri/astronomican/backend/internal/shared/authz"
	"github.com/h4k4ri/astronomican/backend/internal/shared/response"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) RegisterRoutes(r chi.Router) {
	r.With(authz.Require("integrations.read")).Get("/", h.ListIntegrations)
	r.With(authz.Require("integrations.write")).Post("/", h.CreateIntegration)
	r.With(authz.Require("integrations.read")).Get("/{id}", h.GetIntegration)
	r.With(authz.Require("integrations.write")).Put("/{id}", h.UpdateIntegration)
	r.With(authz.Require("integrations.delete")).Delete("/{id}", h.DeleteIntegration)
	r.With(authz.Require("integrations.execute")).Post("/slack/test", h.SendTestMessage)
}

func (h *Handler) ListIntegrations(w http.ResponseWriter, r *http.Request) {
	claims, err := auth.GetClaimsFromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	integrations, err := h.service.GetAll(r.Context(), claims.UserID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.Success(w, integrations)
}

func (h *Handler) CreateIntegration(w http.ResponseWriter, r *http.Request) {
	claims, err := auth.GetClaimsFromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req CreateIntegrationRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	if req.Type == "" {
		response.Error(w, http.StatusBadRequest, "type is required")
		return
	}
	if req.Name == "" {
		response.Error(w, http.StatusBadRequest, "name is required")
		return
	}
	if req.Config == "" {
		response.Error(w, http.StatusBadRequest, "config is required")
		return
	}

	var integration *Integration

	switch req.Type {
	case "slack":
		var config SlackConfig
		if err := json.Unmarshal([]byte(req.Config), &config); err != nil {
			response.Error(w, http.StatusBadRequest, "Invalid slack config")
			return
		}
		if config.WebhookURL == "" {
			response.Error(w, http.StatusBadRequest, "webhook_url is required for slack integration")
			return
		}
		integration, err = h.service.CreateSlackIntegration(r.Context(), claims.UserID, req.Name, &config)
	default:
		response.Error(w, http.StatusBadRequest, "unsupported integration type")
		return
	}

	if err != nil {
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.Created(w, integration)
}

func (h *Handler) GetIntegration(w http.ResponseWriter, r *http.Request) {
	claims, err := auth.GetClaimsFromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	id := chi.URLParam(r, "id")

	integration, err := h.service.GetByID(r.Context(), id, claims.UserID)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			response.Error(w, http.StatusNotFound, "Integration not found")
			return
		}
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.Success(w, integration)
}

func (h *Handler) UpdateIntegration(w http.ResponseWriter, r *http.Request) {
	claims, err := auth.GetClaimsFromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	id := chi.URLParam(r, "id")

	var req UpdateIntegrationRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	integration, err := h.service.Update(r.Context(), id, claims.UserID, &req)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			response.Error(w, http.StatusNotFound, "Integration not found")
			return
		}
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.Success(w, integration)
}

func (h *Handler) DeleteIntegration(w http.ResponseWriter, r *http.Request) {
	claims, err := auth.GetClaimsFromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	id := chi.URLParam(r, "id")

	err = h.service.Delete(r.Context(), id, claims.UserID)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			response.Error(w, http.StatusNotFound, "Integration not found")
			return
		}
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.SuccessMessage(w, "Integration deleted successfully")
}

func (h *Handler) SendTestMessage(w http.ResponseWriter, r *http.Request) {
	claims, err := auth.GetClaimsFromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req SendTestNotificationRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	if req.Message == "" {
		response.Error(w, http.StatusBadRequest, "message is required")
		return
	}

	err = h.service.SendTestMessage(r.Context(), claims.UserID, req.Message)
	if err != nil {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}

	response.SuccessMessage(w, "Mensagem de teste enviada com sucesso!")
}
