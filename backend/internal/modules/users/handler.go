package users

import (
	"encoding/json"
	"errors"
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

// writePolicyError answers authorization/guard errors from the service.
func writePolicyError(w http.ResponseWriter, err error) bool {
	switch {
	case errors.Is(err, ErrForbidden):
		response.Error(w, http.StatusForbidden, err.Error())
	case errors.Is(err, ErrLastAdmin):
		response.Error(w, http.StatusConflict, err.Error())
	default:
		return false
	}
	return true
}

func (h *Handler) RegisterRoutes(r chi.Router) {
	r.With(authz.Require("users.read")).Get("/", h.ListUsers)
	r.With(authz.Require("users.write")).Post("/", h.CreateUser)
	r.With(authz.Require("users.read")).Get("/{id}", h.GetUser)
	r.With(authz.Require("users.write")).Put("/{id}", h.UpdateUser)
	r.With(authz.Require("users.delete")).Delete("/{id}", h.DeleteUser)
	r.With(authz.Require("users.write")).Post("/{id}/roles", h.AssignRoles)
	r.With(authz.Require("users.delete")).Delete("/{id}/roles/{roleName}", h.RemoveRole)
}

func (h *Handler) ListUsers(w http.ResponseWriter, r *http.Request) {
	users, total, err := h.service.GetAll(r.Context(), 50, 0)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	if users == nil {
		users = []User{}
	}

	response.Success(w, map[string]interface{}{
		"users": users,
		"total": total,
	})
}

func (h *Handler) CreateUser(w http.ResponseWriter, r *http.Request) {
	var req CreateUserRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	user, err := h.service.Create(r.Context(), &req)
	if err != nil {
		if writePolicyError(w, err) {
			return
		}
		if strings.Contains(err.Error(), "required") || strings.Contains(err.Error(), "at least") {
			response.Error(w, http.StatusBadRequest, err.Error())
			return
		}
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.Created(w, user)
}

func (h *Handler) GetUser(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	user, err := h.service.GetByID(r.Context(), id)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			response.Error(w, http.StatusNotFound, "User not found")
			return
		}
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.Success(w, user)
}

func (h *Handler) UpdateUser(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	var req UpdateUserRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	user, err := h.service.Update(r.Context(), id, &req)
	if err != nil {
		if writePolicyError(w, err) {
			return
		}
		if strings.Contains(err.Error(), "not found") {
			response.Error(w, http.StatusNotFound, "User not found")
			return
		}
		if strings.Contains(err.Error(), "at least") {
			response.Error(w, http.StatusBadRequest, err.Error())
			return
		}
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.Success(w, user)
}

func (h *Handler) DeleteUser(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	err := h.service.Delete(r.Context(), id)
	if err != nil {
		if writePolicyError(w, err) {
			return
		}
		if strings.Contains(err.Error(), "not found") {
			response.Error(w, http.StatusNotFound, "User not found")
			return
		}
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.SuccessMessage(w, "User deleted successfully")
}

func (h *Handler) AssignRoles(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	var req AssignRolesRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	err := h.service.AssignRoles(r.Context(), id, &req)
	if err != nil {
		if writePolicyError(w, err) {
			return
		}
		if strings.Contains(err.Error(), "not found") || strings.Contains(err.Error(), "required") {
			response.Error(w, http.StatusBadRequest, err.Error())
			return
		}
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.SuccessMessage(w, "Roles assigned successfully")
}

func (h *Handler) RemoveRole(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	roleName := chi.URLParam(r, "roleName")

	err := h.service.RemoveRole(r.Context(), id, roleName)
	if err != nil {
		if writePolicyError(w, err) {
			return
		}
		if strings.Contains(err.Error(), "not found") {
			response.Error(w, http.StatusNotFound, "User or role not found")
			return
		}
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.SuccessMessage(w, "Role removed successfully")
}
