package roles

import (
	"encoding/json"
	"net/http"
	"strings"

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
	r.With(authz.Require("roles.read")).Get("/", h.ListRoles)
	r.With(authz.Require("roles.write")).Post("/", h.CreateRole)
	r.With(authz.Require("roles.read")).Get("/{id}", h.GetRole)
	r.With(authz.Require("roles.write")).Put("/{id}", h.UpdateRole)
	r.With(authz.Require("roles.delete")).Delete("/{id}", h.DeleteRole)
	r.With(authz.Require("roles.write")).Post("/{id}/permissions", h.AssignPermissions)
	r.With(authz.Require("roles.delete")).Delete("/{id}/permissions/{permName}", h.RemovePermission)
}

func (h *Handler) ListRoles(w http.ResponseWriter, r *http.Request) {
	roles, total, err := h.service.GetAll(r.Context(), 50, 0)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	if roles == nil {
		roles = []Role{}
	}

	response.Success(w, map[string]interface{}{
		"roles": roles,
		"total": total,
	})
}

func (h *Handler) CreateRole(w http.ResponseWriter, r *http.Request) {
	var req CreateRoleRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	role, err := h.service.Create(r.Context(), &req)
	if err != nil {
		if strings.Contains(err.Error(), "required") || strings.Contains(err.Error(), "already exists") {
			response.Error(w, http.StatusBadRequest, err.Error())
			return
		}
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.Created(w, role)
}

func (h *Handler) GetRole(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	role, err := h.service.GetByID(r.Context(), id)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			response.Error(w, http.StatusNotFound, "Role not found")
			return
		}
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.Success(w, role)
}

func (h *Handler) UpdateRole(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	var req UpdateRoleRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	role, err := h.service.Update(r.Context(), id, &req)
	if err != nil {
		if strings.Contains(err.Error(), "not found") || strings.Contains(err.Error(), "cannot modify") || strings.Contains(err.Error(), "already exists") {
			response.Error(w, http.StatusBadRequest, err.Error())
			return
		}
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.Success(w, role)
}

func (h *Handler) DeleteRole(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	err := h.service.Delete(r.Context(), id)
	if err != nil {
		if strings.Contains(err.Error(), "not found") || strings.Contains(err.Error(), "cannot delete") {
			response.Error(w, http.StatusBadRequest, err.Error())
			return
		}
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.SuccessMessage(w, "Role deleted successfully")
}

func (h *Handler) AssignPermissions(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	var req AssignPermissionsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	err := h.service.AssignPermissions(r.Context(), id, &req)
	if err != nil {
		if strings.Contains(err.Error(), "not found") || strings.Contains(err.Error(), "required") || strings.Contains(err.Error(), "cannot modify") {
			response.Error(w, http.StatusBadRequest, err.Error())
			return
		}
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.SuccessMessage(w, "Permissions assigned successfully")
}

func (h *Handler) RemovePermission(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	permName := chi.URLParam(r, "permName")

	err := h.service.RemovePermission(r.Context(), id, permName)
	if err != nil {
		if strings.Contains(err.Error(), "not found") || strings.Contains(err.Error(), "cannot modify") {
			response.Error(w, http.StatusBadRequest, err.Error())
			return
		}
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.SuccessMessage(w, "Permission removed successfully")
}
