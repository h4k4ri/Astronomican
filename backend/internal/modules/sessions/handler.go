package sessions

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/h4k4ri/astronomican/backend/internal/shared/authctx"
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
	r.With(authz.Require("auth.sessions.read")).Get("/", h.List)
	r.With(authz.Require("auth.sessions.read")).Delete("/{id}", h.Revoke)
	r.With(authz.Require("auth.sessions.read")).Delete("/others", h.RevokeOthers)
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	claims, err := authctx.GetClaimsFromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	hash := refreshTokenHashFromRequest(r)
	sessions, err := h.service.ListActiveByUser(r.Context(), claims.GetUserID(), hash)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}
	response.Success(w, map[string]interface{}{
		"sessions": sessions,
		"total":    len(sessions),
	})
}

func (h *Handler) Revoke(w http.ResponseWriter, r *http.Request) {
	claims, err := authctx.GetClaimsFromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	sessionID := chi.URLParam(r, "id")
	if sessionID == "" {
		response.Error(w, http.StatusBadRequest, "session id is required")
		return
	}
	if err := h.service.Revoke(r.Context(), sessionID, claims.GetUserID()); err != nil {
		response.Error(w, http.StatusNotFound, err.Error())
		return
	}
	response.SuccessMessage(w, "Sessão revogada com sucesso")
}

func (h *Handler) RevokeOthers(w http.ResponseWriter, r *http.Request) {
	claims, err := authctx.GetClaimsFromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	hash := refreshTokenHashFromRequest(r)
	n, err := h.service.RevokeOthers(r.Context(), claims.GetUserID(), hash)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}
	response.Success(w, map[string]interface{}{
		"revoked_count": n,
		"message":       "Sessões revogadas com sucesso",
	})
}

func refreshTokenHashFromRequest(r *http.Request) string {
	cookie, err := r.Cookie("refresh_token")
	if err != nil || cookie.Value == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(cookie.Value))
	return hex.EncodeToString(sum[:])
}
