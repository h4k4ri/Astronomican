package agents

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"

	"github.com/go-chi/chi/v5"
	"github.com/h4k4ri/astronomican/backend/internal/shared/authctx"
	"github.com/h4k4ri/astronomican/backend/internal/shared/authz"
	"github.com/h4k4ri/astronomican/backend/internal/shared/response"
)

// distFiles are the only files served from the agent distribution dir.
var distFiles = []string{"astronomican-agent-linux-amd64", "install.sh", "astronomican-agent.service"}

type Handler struct {
	svc     *Service
	distDir string

	distMu   sync.Mutex
	distHash map[string]string
}

func NewHandler(svc *Service, distDir string) *Handler {
	return &Handler{svc: svc, distDir: distDir}
}

// RegisterRoutes mounts the authenticated API under /agents.
func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Route("/agents", func(ar chi.Router) {
		ar.With(authz.Require("agents.read")).Get("/", h.List)
		ar.With(authz.Require("agents.read")).Get("/ca", h.CA)
		ar.With(authz.Require("agents.read")).Get("/jobs", h.ListJobs)
		ar.With(authz.Require("agents.read")).Get("/enrollment-tokens", h.ListTokens)
		ar.With(authz.Require("agents.write")).Post("/enrollment-tokens", h.CreateToken)
		ar.With(authz.Require("agents.delete")).Delete("/enrollment-tokens/{id}", h.DeleteToken)
		ar.With(authz.Require("agents.read")).Get("/{id}", h.Get)
		ar.With(authz.Require("agents.delete")).Post("/{id}/revoke", h.Revoke)
		ar.With(authz.Require("agents.write")).Post("/{id}/token/rotate", h.RotateToken)
		ar.With(authz.Require("agents.delete")).Delete("/{id}", h.Delete)
		ar.With(authz.Require("agents.read")).Get("/{id}/images", h.ListImages)
		ar.With(authz.Require("agents.write")).Post("/{id}/images", h.DownloadImage)
		ar.With(authz.Require("agents.delete")).Delete("/{id}/images/{name}", h.DeleteImage)
	})
}

// RegisterPublicRoutes serves the agent binary and install script without
// authentication (a node has no session). They are not secret; the UI shows
// their SHA-256 so the admin's command verifies what it downloaded.
func (h *Handler) RegisterPublicRoutes(r chi.Router) {
	r.Get("/agent-dist/{file}", h.Dist)
}

func userID(r *http.Request) string {
	if c, err := authctx.GetClaimsFromContext(r.Context()); err == nil {
		return c.GetUserID()
	}
	return ""
}

func writeErr(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		response.Error(w, http.StatusNotFound, err.Error())
	case errors.Is(err, ErrAgentOffline), errors.Is(err, ErrNotDispatched), errors.Is(err, ErrAgentDisconnected):
		response.Error(w, http.StatusConflict, err.Error())
	default:
		response.Error(w, http.StatusBadRequest, err.Error())
	}
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.ListAgents(r.Context())
	if err != nil {
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}
	response.Success(w, list)
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	a, err := h.svc.GetAgent(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	response.Success(w, a)
}

type caResponse struct {
	CAInfo
	Dist map[string]string `json:"dist"` // file -> sha256 (only files present)
}

func (h *Handler) CA(w http.ResponseWriter, r *http.Request) {
	response.Success(w, caResponse{CAInfo: h.svc.CAInfo(), Dist: h.distHashes()})
}

func (h *Handler) ListJobs(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	jobs, err := h.svc.ListJobs(r.Context(), r.URL.Query().Get("agent_id"), limit)
	if err != nil {
		writeErr(w, err)
		return
	}
	response.Success(w, jobs)
}

func (h *Handler) ListTokens(w http.ResponseWriter, r *http.Request) {
	list, err := h.svc.ListEnrollmentTokens(r.Context())
	if err != nil {
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}
	response.Success(w, list)
}

func (h *Handler) CreateToken(w http.ResponseWriter, r *http.Request) {
	var req CreateEnrollmentTokenRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	res, err := h.svc.CreateEnrollmentToken(r.Context(), userID(r), req)
	if err != nil {
		writeErr(w, err)
		return
	}
	response.Created(w, res)
}

func (h *Handler) DeleteToken(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.DeleteEnrollmentToken(r.Context(), chi.URLParam(r, "id")); err != nil {
		writeErr(w, err)
		return
	}
	response.SuccessMessage(w, "Token removido")
}

func (h *Handler) Revoke(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.Revoke(r.Context(), chi.URLParam(r, "id"), userID(r)); err != nil {
		writeErr(w, err)
		return
	}
	response.SuccessMessage(w, "Agente revogado")
}

// RotateToken returns the new agent token once.
func (h *Handler) RotateToken(w http.ResponseWriter, r *http.Request) {
	var req RotateTokenRequest
	if r.ContentLength != 0 {
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil && !errors.Is(err, io.EOF) {
			response.Error(w, http.StatusBadRequest, "Invalid request body")
			return
		}
	}
	res, err := h.svc.RotateToken(r.Context(), chi.URLParam(r, "id"), userID(r), req)
	if err != nil {
		writeErr(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	response.Success(w, res)
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.DeleteAgent(r.Context(), chi.URLParam(r, "id")); err != nil {
		writeErr(w, err)
		return
	}
	response.SuccessMessage(w, "Agente removido")
}

func (h *Handler) ListImages(w http.ResponseWriter, r *http.Request) {
	images, err := h.svc.ListImages(r.Context(), chi.URLParam(r, "id"), userID(r))
	if err != nil {
		writeErr(w, err)
		return
	}
	out := make([]map[string]any, 0, len(images))
	for _, img := range images {
		out = append(out, map[string]any{
			"file_name": img.GetFileName(), "size_bytes": img.GetSizeBytes(),
			"sha256": img.GetSha256(), "modified_unix": img.GetModifiedUnix(),
		})
	}
	response.Success(w, out)
}

func (h *Handler) DownloadImage(w http.ResponseWriter, r *http.Request) {
	var req DownloadImageRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if err := h.svc.DownloadImage(r.Context(), chi.URLParam(r, "id"), userID(r), req); err != nil {
		writeErr(w, err)
		return
	}
	response.Accepted(w, map[string]string{"status": "queued"})
}

func (h *Handler) DeleteImage(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.DeleteImage(r.Context(), chi.URLParam(r, "id"), userID(r), chi.URLParam(r, "name")); err != nil {
		writeErr(w, err)
		return
	}
	response.SuccessMessage(w, "Imagem removida do cache")
}

func (h *Handler) Dist(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "file")
	allowed := false
	for _, f := range distFiles {
		if f == name {
			allowed = true
		}
	}
	if !allowed || h.distDir == "" {
		response.Error(w, http.StatusNotFound, "not found")
		return
	}
	path := filepath.Join(h.distDir, name)
	if _, err := os.Stat(path); err != nil {
		response.Error(w, http.StatusNotFound, "not found")
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	http.ServeFile(w, r, path)
}

// distHashes returns the SHA-256 of each distribution file present.
func (h *Handler) distHashes() map[string]string {
	h.distMu.Lock()
	defer h.distMu.Unlock()
	if h.distHash != nil {
		return h.distHash
	}
	out := map[string]string{}
	if h.distDir != "" {
		for _, name := range distFiles {
			f, err := os.Open(filepath.Join(h.distDir, name))
			if err != nil {
				continue
			}
			sum := sha256.New()
			_, err = io.Copy(sum, f)
			_ = f.Close()
			if err == nil {
				out[name] = hex.EncodeToString(sum.Sum(nil))
			}
		}
	}
	h.distHash = out
	return out
}
