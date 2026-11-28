package notifications

import (
	"context"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/h4k4ri/astronomican/backend/internal/modules/auth"
	"github.com/h4k4ri/astronomican/backend/internal/shared/response"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Get("/", h.ListNotifications)
	r.Post("/read-all", h.MarkAllAsRead)
	r.Get("/unread-count", h.GetUnreadCount)
	r.Put("/{id}/read", h.MarkAsRead)
	r.Delete("/{id}", h.Delete)
}

func (h *Handler) ListNotifications(w http.ResponseWriter, r *http.Request) {
	claims, err := auth.GetClaimsFromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	notifications, err := h.service.GetAll(r.Context(), claims.UserID, 50, 0)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.Success(w, notifications)
}

func (h *Handler) GetUnreadCount(w http.ResponseWriter, r *http.Request) {
	claims, err := auth.GetClaimsFromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	result, err := h.service.GetAll(r.Context(), claims.UserID, 1, 0)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.Success(w, map[string]interface{}{
		"unread_count": result.UnreadCount,
	})
}

func (h *Handler) MarkAsRead(w http.ResponseWriter, r *http.Request) {
	claims, err := auth.GetClaimsFromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	id := chi.URLParam(r, "id")

	err = h.service.MarkAsRead(r.Context(), id, claims.UserID)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			response.Error(w, http.StatusNotFound, "Notification not found")
			return
		}
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.SuccessMessage(w, "Notification marked as read")
}

func (h *Handler) MarkAllAsRead(w http.ResponseWriter, r *http.Request) {
	claims, err := auth.GetClaimsFromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	err = h.service.MarkAllAsRead(r.Context(), claims.UserID)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.SuccessMessage(w, "All notifications marked as read")
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	claims, err := auth.GetClaimsFromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	id := chi.URLParam(r, "id")

	err = h.service.Delete(r.Context(), id, claims.UserID)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			response.Error(w, http.StatusNotFound, "Notification not found")
			return
		}
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.SuccessMessage(w, "Notification deleted")
}

func (h *Handler) CreateForExecution(ctx context.Context, userID, title, message string) {
	h.service.CreateForUser(ctx, userID, title, message, "execution")
}

var GlobalNotificationHandler *Handler

func SetGlobalHandler(h *Handler) {
	GlobalNotificationHandler = h
}
