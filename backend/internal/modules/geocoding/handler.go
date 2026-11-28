package geocoding

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/h4k4ri/astronomican/backend/internal/shared/response"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Get("/countries", h.ListCountries)
	r.Get("/country/{code}/name", h.CountryName)
	r.Get("/lookup", h.Lookup)
	r.Post("/resolve", h.Resolve)
}

func (h *Handler) ensureLoaded(w http.ResponseWriter) bool {
	if err := h.service.Load(); err != nil {
		response.Error(w, http.StatusInternalServerError, "Failed to load geocoding data: "+err.Error())
		return false
	}
	return true
}

func (h *Handler) ListCountries(w http.ResponseWriter, r *http.Request) {
	if !h.ensureLoaded(w) {
		return
	}
	list := h.service.ListCountries()
	response.Success(w, CountriesResponse{Countries: list, Total: len(list)})
}

func (h *Handler) CountryName(w http.ResponseWriter, r *http.Request) {
	if !h.ensureLoaded(w) {
		return
	}
	code := chi.URLParam(r, "code")
	if code == "" {
		response.Error(w, http.StatusBadRequest, "Country code is required")
		return
	}
	name := h.service.CountryName(code)
	if name == "" {
		response.Error(w, http.StatusNotFound, "Country not found")
		return
	}
	response.Success(w, map[string]string{"code": strings.ToUpper(code), "name": name})
}

func (h *Handler) Lookup(w http.ResponseWriter, r *http.Request) {
	if !h.ensureLoaded(w) {
		return
	}
	q := r.URL.Query()
	city := strings.TrimSpace(q.Get("city"))
	country := strings.TrimSpace(q.Get("country"))
	if city == "" {
		response.Error(w, http.StatusBadRequest, "city query parameter is required")
		return
	}
	result, err := h.service.Lookup(city, country)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !result.Found {
		response.Error(w, http.StatusNotFound, "Location not found")
		return
	}
	response.Success(w, result)
}

func (h *Handler) Resolve(w http.ResponseWriter, r *http.Request) {
	if !h.ensureLoaded(w) {
		return
	}
	var req ResolveBatchRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "Invalid request body")
		return
	}
	if len(req.Connections) == 0 {
		response.Success(w, map[string]interface{}{"results": []ResolvedConnection{}})
		return
	}
	results := h.service.ResolveBatch(req.Connections)
	response.Success(w, map[string]interface{}{"results": results})
}
