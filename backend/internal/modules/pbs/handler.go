package pbs

import (
	"encoding/json"
	"errors"
	"net"
	"net/http"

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

// RegisterRoutes mounts the connection CRUD under /pbs.
func (h *Handler) RegisterRoutes(r chi.Router) {
	r.With(authz.Require("pbs.connections.read")).Get("/connections", h.List)
	r.With(authz.Require("pbs.connections.write")).Post("/connections", h.Create)
	r.With(authz.Require("pbs.connections.read")).Get("/connections/{id}", h.Get)
	r.With(authz.Require("pbs.connections.write")).Put("/connections/{id}", h.Update)
	r.With(authz.Require("pbs.connections.delete")).Delete("/connections/{id}", h.Delete)
	r.With(authz.Require("pbs.connections.execute")).Post("/connections/{id}/test", h.Test)
	r.With(authz.Require("pbs.connections.write")).Post("/fingerprint", h.FetchFingerprint)
}

func writeErr(w http.ResponseWriter, err error) {
	var ve *ValidationError
	switch {
	case errors.As(err, &ve):
		response.Error(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, ErrNotFound):
		response.Error(w, http.StatusNotFound, err.Error())
	default:
		response.Error(w, http.StatusInternalServerError, err.Error())
	}
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<16)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		response.Error(w, http.StatusBadRequest, "corpo da requisição inválido")
		return false
	}
	return true
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	out, err := h.service.List(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	response.Success(w, out)
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	c, err := h.service.Get(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	response.Success(w, c)
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	var req ConnectionRequest
	if !decode(w, r, &req) {
		return
	}
	c, err := h.service.Create(r.Context(), &req)
	if err != nil {
		writeErr(w, err)
		return
	}
	response.Created(w, c)
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	var req ConnectionRequest
	if !decode(w, r, &req) {
		return
	}
	c, err := h.service.Update(r.Context(), chi.URLParam(r, "id"), &req)
	if err != nil {
		writeErr(w, err)
		return
	}
	response.Success(w, c)
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	if err := h.service.Delete(r.Context(), chi.URLParam(r, "id")); err != nil {
		writeErr(w, err)
		return
	}
	response.SuccessMessage(w, "Conexão PBS excluída")
}

func (h *Handler) Test(w http.ResponseWriter, r *http.Request) {
	res, err := h.service.Test(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	response.Success(w, res)
}

// FetchFingerprint reads the TLS certificate a PBS address presents so the
// user can confirm it (proxmox-backup-manager cert info) and pin it.
func (h *Handler) FetchFingerprint(w http.ResponseWriter, r *http.Request) {
	var req struct {
		APIURL string `json:"api_url"`
	}
	if !decode(w, r, &req) {
		return
	}
	u, err := NormalizeURL(req.APIURL)
	if err != nil {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	cert, err := security.FetchPeerCertificate(r.Context(), net.JoinHostPort(u.Hostname(), u.Port()), u.Hostname())
	if err != nil {
		response.Error(w, http.StatusBadGateway, err.Error())
		return
	}
	response.Success(w, cert)
}
