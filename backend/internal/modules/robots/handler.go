package robots

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/h4k4ri/astronomican/backend/internal/shared/authctx"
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
	r.With(authz.Require("executions.read")).Get("/", h.List)
	r.With(authz.Require("executions.read")).Get("/executions/{execId}", h.GetExecution)
	r.With(authz.Require("executions.read")).Get("/{id}", h.Get)
	r.With(authz.Require("executions.read")).Get("/{id}/executions", h.ListExecutions)
	r.With(authz.Require("robots.write")).Put("/{id}/config", h.UpdateConfig)
	r.With(authz.Require("robots.write")).Put("/{id}/schedule", h.UpdateSchedule)
	r.With(authz.Require("robots.execute")).Post("/{id}/execute", h.Execute)
}

func userID(r *http.Request) string {
	if c, err := authctx.GetClaimsFromContext(r.Context()); err == nil {
		return c.GetUserID()
	}
	return ""
}

func writeErr(w http.ResponseWriter, err error) {
	var ve *ValidationError
	switch {
	case errors.As(err, &ve):
		response.Error(w, http.StatusBadRequest, ve.Msg)
	case errors.Is(err, ErrNotFound):
		response.Error(w, http.StatusNotFound, err.Error())
	case errors.Is(err, ErrAlreadyRunning):
		response.Error(w, http.StatusConflict, err.Error())
	case errors.Is(err, ErrNoTargets):
		response.Error(w, http.StatusUnprocessableEntity, err.Error())
	default:
		response.Error(w, http.StatusInternalServerError, "erro interno ao processar robôs")
	}
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	out, err := h.service.List(r.Context())
	if err != nil {
		h.service.log.Error("robôs: listar: %v", err)
		writeErr(w, err)
		return
	}
	response.Success(w, out)
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	out, err := h.service.Get(r.Context(), chi.URLParam(r, "id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	response.Success(w, out)
}

func decodeBody(w http.ResponseWriter, r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	dec := json.NewDecoder(r.Body)
	dec.UseNumber()
	if err := dec.Decode(v); err != nil {
		return invalid("corpo da requisição inválido")
	}
	return nil
}

func (h *Handler) UpdateConfig(w http.ResponseWriter, r *http.Request) {
	var req UpdateConfigRequest
	if err := decodeBody(w, r, &req); err != nil {
		writeErr(w, err)
		return
	}
	out, err := h.service.UpdateConfig(r.Context(), chi.URLParam(r, "id"), &req, userID(r), security.ClientIP(r))
	if err != nil {
		if !isClientErr(err) {
			h.service.log.Error("robôs: salvar configuração: %v", err)
		}
		writeErr(w, err)
		return
	}
	response.Success(w, out)
}

// UpdateSchedule is the legacy endpoint: {cron_expression, is_enabled}.
func (h *Handler) UpdateSchedule(w http.ResponseWriter, r *http.Request) {
	var body struct {
		CronExpression *string `json:"cron_expression"`
		IsEnabled      *bool   `json:"is_enabled"`
	}
	if err := decodeBody(w, r, &body); err != nil {
		writeErr(w, err)
		return
	}
	req := &UpdateConfigRequest{CronExpression: body.CronExpression, IsEnabled: body.IsEnabled}
	out, err := h.service.UpdateConfig(r.Context(), chi.URLParam(r, "id"), req, userID(r), security.ClientIP(r))
	if err != nil {
		writeErr(w, err)
		return
	}
	response.Success(w, out)
}

func isClientErr(err error) bool {
	var ve *ValidationError
	return errors.As(err, &ve) || errors.Is(err, ErrNotFound) || errors.Is(err, ErrAlreadyRunning) || errors.Is(err, ErrNoTargets)
}

// Execute starts a run in the background and answers 202 with the execution;
// the client polls GET /robots/executions/{id} until it is no longer running.
func (h *Handler) Execute(w http.ResponseWriter, r *http.Request) {
	exec, err := h.service.Start(r.Context(), chi.URLParam(r, "id"), TriggerManual, userID(r))
	if err != nil {
		if !isClientErr(err) {
			h.service.log.Error("robôs: executar: %v", err)
		}
		writeErr(w, err)
		return
	}
	response.Accepted(w, map[string]any{"execution": exec})
}

func (h *Handler) ListExecutions(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))
	withReport := q.Get("include") == "report"
	out, err := h.service.ListExecutions(r.Context(), chi.URLParam(r, "id"), limit, offset, withReport)
	if err != nil {
		writeErr(w, err)
		return
	}
	response.Success(w, out)
}

func (h *Handler) GetExecution(w http.ResponseWriter, r *http.Request) {
	out, err := h.service.GetExecution(r.Context(), chi.URLParam(r, "execId"))
	if err != nil {
		writeErr(w, err)
		return
	}
	response.Success(w, out)
}
