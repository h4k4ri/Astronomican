package permissions

import (
	"net/http"

	"github.com/go-chi/chi/v5"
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
	r.With(authz.Require("permissions.read")).Get("/", h.ListPermissions)
}

func (h *Handler) ListPermissions(w http.ResponseWriter, r *http.Request) {
	resource := chi.URLParam(r, "resource")

	var permissions []Permission
	var err error

	if resource != "" {
		permissions, err = h.service.GetByResource(r.Context(), resource)
	} else {
		permissions, err = h.service.GetAll(r.Context())
	}

	if err != nil {
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.Success(w, map[string]interface{}{
		"permissions": permissions,
		"total":       len(permissions),
	})
}
