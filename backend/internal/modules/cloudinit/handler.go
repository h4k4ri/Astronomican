package cloudinit

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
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
	r.Route("/cloudinit", func(cr chi.Router) {
		cr.With(authz.Require("cloudinit.read")).Get("/images", h.ListImages)
		cr.With(authz.Require("cloudinit.write")).Post("/images", h.CreateImage)
		cr.With(authz.Require("cloudinit.read")).Get("/images/{id}", h.GetImage)
		cr.With(authz.Require("cloudinit.delete")).Delete("/images/{id}", h.DeleteImage)
		cr.With(authz.Require("cloudinit.read")).Get("/templates", h.ListTemplates)
		cr.With(authz.Require("cloudinit.write")).Post("/templates", h.CreateTemplate)
		cr.With(authz.Require("cloudinit.read")).Get("/templates/{id}", h.GetTemplate)
		cr.With(authz.Require("cloudinit.delete")).Delete("/templates/{id}", h.DeleteTemplate)
		cr.With(authz.Require("cloudinit.read")).Get("/users", h.ListUsers)
		cr.With(authz.Require("cloudinit.write")).Post("/users", h.CreateUser)
		cr.With(authz.Require("cloudinit.read")).Get("/users/{id}", h.GetUser)
		cr.With(authz.Require("cloudinit.delete")).Delete("/users/{id}", h.DeleteUser)
		cr.With(authz.Require("cloudinit.read")).Get("/network-options", h.ListDeploymentNetworkOptions)
		cr.With(authz.Require("cloudinit.read")).Get("/pools", h.ListResourcePools)
		cr.With(authz.Require("cloudinit.read")).Get("/executor", h.GetExecutor)

		cr.With(authz.Require("cloudinit.read")).Get("/deployments", h.ListDeployments)
		cr.With(authz.Require("cloudinit.write")).Post("/deployments", h.CreateDeployment)
		cr.With(authz.Require("cloudinit.read")).Get("/deployments/{id}", h.GetDeployment)
		cr.With(authz.Require("cloudinit.delete")).Delete("/deployments/{id}", h.DeleteDeployment)
		cr.With(authz.Require("cloudinit.execute")).Post("/deployments/{id}/start", h.StartDeployment)
		cr.With(authz.Require("cloudinit.execute")).Post("/deployments/{id}/stop", h.StopDeployment)
	})

	r.Route("/jobs", func(jr chi.Router) {
		jr.With(authz.Require("cloudinit.read")).Get("/", h.ListJobs)
		jr.With(authz.Require("cloudinit.read")).Get("/{id}", h.GetJob)
		jr.With(authz.Require("cloudinit.read")).Get("/{id}/events", h.GetJobEvents)
	})
}

func (h *Handler) ListImages(w http.ResponseWriter, r *http.Request) {
	if !isAuthenticated(r) {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	images, err := h.service.ListImages(r.Context())
	if err != nil {
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.Success(w, images)
}

func (h *Handler) CreateImage(w http.ResponseWriter, r *http.Request) {
	if !isAuthenticated(r) {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req CreateImageRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	image, err := h.service.CreateImage(r.Context(), &req)
	if err != nil {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}

	response.Created(w, image)
}

func (h *Handler) GetImage(w http.ResponseWriter, r *http.Request) {
	if !isAuthenticated(r) {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	image, err := h.service.GetImage(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusNotFound, err.Error())
		return
	}

	response.Success(w, image)
}

func (h *Handler) DeleteImage(w http.ResponseWriter, r *http.Request) {
	if !isAuthenticated(r) {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	if err := h.service.DeleteImage(r.Context(), chi.URLParam(r, "id")); err != nil {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}

	response.SuccessMessage(w, "Image deleted successfully")
}

func (h *Handler) ListTemplates(w http.ResponseWriter, r *http.Request) {
	if !isAuthenticated(r) {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	templates, err := h.service.ListTemplates(r.Context())
	if err != nil {
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.Success(w, templates)
}

func (h *Handler) CreateTemplate(w http.ResponseWriter, r *http.Request) {
	if !isAuthenticated(r) {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req CreateTemplateRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	result, err := h.service.CreateTemplate(r.Context(), &req)
	if err != nil {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}

	response.Accepted(w, result)
}

func (h *Handler) GetTemplate(w http.ResponseWriter, r *http.Request) {
	if !isAuthenticated(r) {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	template, err := h.service.GetTemplate(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusNotFound, err.Error())
		return
	}

	response.Success(w, template)
}

func (h *Handler) DeleteTemplate(w http.ResponseWriter, r *http.Request) {
	if !isAuthenticated(r) {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	if err := h.service.DeleteTemplate(r.Context(), chi.URLParam(r, "id")); err != nil {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}

	response.SuccessMessage(w, "Template deleted successfully")
}

func (h *Handler) ListUsers(w http.ResponseWriter, r *http.Request) {
	if !isAuthenticated(r) {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	users, err := h.service.ListUsers(r.Context())
	if err != nil {
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.Success(w, users)
}

func (h *Handler) CreateUser(w http.ResponseWriter, r *http.Request) {
	if !isAuthenticated(r) {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req CreateCloudInitUserRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	user, err := h.service.CreateUser(r.Context(), &req)
	if err != nil {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}

	response.Created(w, user)
}

func (h *Handler) GetUser(w http.ResponseWriter, r *http.Request) {
	if !isAuthenticated(r) {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	user, err := h.service.GetUser(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusNotFound, err.Error())
		return
	}

	response.Success(w, user)
}

func (h *Handler) DeleteUser(w http.ResponseWriter, r *http.Request) {
	if !isAuthenticated(r) {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	if err := h.service.DeleteUser(r.Context(), chi.URLParam(r, "id")); err != nil {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}

	response.SuccessMessage(w, "User deleted successfully")
}

func (h *Handler) ListResourcePools(w http.ResponseWriter, r *http.Request) {
	if !isAuthenticated(r) {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	connectionID := r.URL.Query().Get("connection_id")
	pools, err := h.service.ListResourcePools(r.Context(), connectionID)
	if err != nil {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}

	response.Success(w, pools)
}

func (h *Handler) ListDeploymentNetworkOptions(w http.ResponseWriter, r *http.Request) {
	if !isAuthenticated(r) {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	nodeID := r.URL.Query().Get("node_id")
	options, err := h.service.ListDeploymentNetworkOptions(r.Context(), nodeID)
	if err != nil {
		switch {
		case strings.Contains(err.Error(), "not found"):
			response.Error(w, http.StatusNotFound, err.Error())
		default:
			response.Error(w, http.StatusBadRequest, err.Error())
		}
		return
	}

	response.Success(w, options)
}

func (h *Handler) ListDeployments(w http.ResponseWriter, r *http.Request) {
	if !isAuthenticated(r) {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	deployments, err := h.service.ListDeployments(r.Context())
	if err != nil {
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.Success(w, deployments)
}

func (h *Handler) CreateDeployment(w http.ResponseWriter, r *http.Request) {
	if !isAuthenticated(r) {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req CreateDeploymentRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	result, err := h.service.CreateDeployment(r.Context(), &req)
	if err != nil {
		response.Error(w, deploymentErrorStatus(err), err.Error())
		return
	}

	response.Accepted(w, result)
}

func (h *Handler) GetDeployment(w http.ResponseWriter, r *http.Request) {
	if !isAuthenticated(r) {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	deployment, err := h.service.GetDeployment(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusNotFound, err.Error())
		return
	}

	response.Success(w, deployment)
}

func (h *Handler) DeleteDeployment(w http.ResponseWriter, r *http.Request) {
	if !isAuthenticated(r) {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	result, err := h.service.DeleteDeployment(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, deploymentErrorStatus(err), err.Error())
		return
	}

	response.Accepted(w, result)
}

func (h *Handler) StartDeployment(w http.ResponseWriter, r *http.Request) {
	if !isAuthenticated(r) {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	result, err := h.service.StartDeployment(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, deploymentErrorStatus(err), err.Error())
		return
	}

	response.Accepted(w, result)
}

func (h *Handler) StopDeployment(w http.ResponseWriter, r *http.Request) {
	if !isAuthenticated(r) {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	result, err := h.service.StopDeployment(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, deploymentErrorStatus(err), err.Error())
		return
	}

	response.Accepted(w, result)
}

func (h *Handler) GetJob(w http.ResponseWriter, r *http.Request) {
	if !isAuthenticated(r) {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	job, err := h.service.GetJob(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusNotFound, err.Error())
		return
	}

	response.Success(w, job)
}

func (h *Handler) ListJobs(w http.ResponseWriter, r *http.Request) {
	if !isAuthenticated(r) {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	limit := 50
	if rawLimit := r.URL.Query().Get("limit"); rawLimit != "" {
		if parsedLimit, err := strconv.Atoi(rawLimit); err == nil && parsedLimit > 0 {
			limit = parsedLimit
		}
	}

	jobs, err := h.service.ListJobs(r.Context(), limit)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	if jobs == nil {
		jobs = []Job{}
	}

	response.Success(w, jobs)
}

func (h *Handler) GetJobEvents(w http.ResponseWriter, r *http.Request) {
	if !isAuthenticated(r) {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	job, err := h.service.GetJob(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		response.Error(w, http.StatusNotFound, err.Error())
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	_, _ = w.Write([]byte("event: job\ndata: "))
	payload, _ := json.Marshal(job)
	_, _ = w.Write(payload)
	_, _ = w.Write([]byte("\n\n"))
}

// deploymentErrorStatus maps deployment action errors to an HTTP status.
func deploymentErrorStatus(err error) int {
	if errors.Is(err, ErrDeploymentBusy) || errors.Is(err, ErrVMIDReserved) || errors.Is(err, ErrNoVM) {
		return http.StatusConflict
	}
	return http.StatusBadRequest
}

func isAuthenticated(r *http.Request) bool {
	_, err := auth.GetClaimsFromContext(r.Context())
	return err == nil
}

// GetExecutor tells whether jobs for a node run through its agent or SSH.
func (h *Handler) GetExecutor(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	connectionID, nodeName := strings.TrimSpace(q.Get("connection_id")), strings.TrimSpace(q.Get("node_name"))
	if connectionID == "" || nodeName == "" {
		response.Error(w, http.StatusBadRequest, "connection_id and node_name are required")
		return
	}
	response.Success(w, h.service.ExecutorFor(r.Context(), connectionID, nodeName))
}
