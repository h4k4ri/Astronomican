package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/h4k4ri/astronomican/backend/internal/shared/authctx"
	"github.com/h4k4ri/astronomican/backend/internal/shared/response"
	"github.com/h4k4ri/astronomican/backend/internal/shared/security"
)

const (
	accessTokenCookieName  = "access_token"
	refreshTokenCookieName = "refresh_token"
	accessTokenMaxAge      = 2 * 60 * 60
	refreshTokenMaxAge     = 7 * 24 * 60 * 60
)

var (
	ErrClaimsNotFound = authctx.ErrClaimsNotFound
)

type Handler struct {
	service   *Service
	cookieCfg CookieConfig
	issueCSRF func(http.ResponseWriter) (string, error)
	limiter   *security.LoginLimiter
}

type CookieConfig struct {
	Domain   string
	SameSite http.SameSite
}

func NewHandler(service *Service, cookieCfg CookieConfig) *Handler {
	return &Handler{service: service, cookieCfg: cookieCfg}
}

// SetCSRFIssuer installs the function that rotates the CSRF token. It is
// called on login and logout so a token planted before authentication
// (cookie fixation) never stays valid for the new session.
func (h *Handler) SetCSRFIssuer(issue func(http.ResponseWriter) (string, error)) {
	h.issueCSRF = issue
}

// SetLoginLimiter enables brute-force throttling of /auth/login.
func (h *Handler) SetLoginLimiter(l *security.LoginLimiter) {
	h.limiter = l
}

func (h *Handler) rotateCSRF(w http.ResponseWriter) {
	if h.issueCSRF != nil {
		_, _ = h.issueCSRF(w)
	}
}

func (h *Handler) RegisterRoutes(r chi.Router) {
	r.Post("/login", h.Login)
	r.Post("/refresh", h.Refresh)
	r.Post("/logout", h.Logout)
	r.Post("/logout-all", h.LogoutAll)
	r.Get("/me", h.Me)
}

func parseSameSite(s string) http.SameSite {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "strict":
		return http.SameSiteStrictMode
	case "none":
		return http.SameSiteNoneMode
	default:
		return http.SameSiteLaxMode
	}
}

func (h *Handler) setAuthCookies(w http.ResponseWriter, r *http.Request, accessToken, refreshToken string) {
	// The API only serves HTTPS, so auth cookies are always Secure.
	secure := true
	http.SetCookie(w, &http.Cookie{
		Name:     accessTokenCookieName,
		Value:    accessToken,
		Path:     "/",
		Domain:   h.cookieCfg.Domain,
		HttpOnly: true,
		Secure:   secure,
		SameSite: h.cookieCfg.SameSite,
		MaxAge:   accessTokenMaxAge,
	})
	if refreshToken != "" {
		http.SetCookie(w, &http.Cookie{
			Name:     refreshTokenCookieName,
			Value:    refreshToken,
			Path:     "/",
			Domain:   h.cookieCfg.Domain,
			HttpOnly: true,
			Secure:   secure,
			SameSite: h.cookieCfg.SameSite,
			MaxAge:   refreshTokenMaxAge,
		})
	}
}

func (h *Handler) clearAuthCookies(w http.ResponseWriter, r *http.Request) {
	// The API only serves HTTPS, so auth cookies are always Secure.
	secure := true
	for _, name := range []string{accessTokenCookieName, refreshTokenCookieName} {
		http.SetCookie(w, &http.Cookie{
			Name:     name,
			Value:    "",
			Path:     "/",
			Domain:   h.cookieCfg.Domain,
			HttpOnly: true,
			Secure:   secure,
			SameSite: h.cookieCfg.SameSite,
			MaxAge:   -1,
		})
	}
}

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var req LoginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	if req.Email == "" {
		response.Error(w, http.StatusBadRequest, "email is required")
		return
	}
	if req.Password == "" {
		response.Error(w, http.StatusBadRequest, "password is required")
		return
	}

	ip := security.ClientIP(r)
	if h.limiter != nil {
		if ok, retry := h.limiter.Allow(req.Email, ip); !ok {
			w.Header().Set("Retry-After", strconv.Itoa(int(retry.Seconds())+1))
			response.Error(w, http.StatusTooManyRequests, "Muitas tentativas de login. Tente novamente mais tarde.")
			return
		}
	}
	ua := r.UserAgent()
	accessToken, refreshToken, user, permissions, err := h.service.Login(r.Context(), req.Email, req.Password, ip, ua)
	if err != nil {
		if h.limiter != nil {
			h.limiter.Failure(req.Email, ip)
		}
		response.Error(w, http.StatusUnauthorized, err.Error())
		return
	}
	if h.limiter != nil {
		h.limiter.Success(req.Email)
	}

	h.setAuthCookies(w, r, accessToken, refreshToken)
	h.rotateCSRF(w)

	response.Success(w, map[string]interface{}{
		"user":        user,
		"permissions": permissions,
	})
}

func (h *Handler) Refresh(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie(refreshTokenCookieName)
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "refresh token not found")
		return
	}

	ip := security.ClientIP(r)
	ua := r.UserAgent()
	accessToken, newRefreshToken, user, permissions, err := h.service.Refresh(r.Context(), cookie.Value, ip, ua)
	if err != nil {
		response.Error(w, http.StatusUnauthorized, err.Error())
		return
	}

	h.setAuthCookies(w, r, accessToken, newRefreshToken)

	response.Success(w, map[string]interface{}{
		"user":        user,
		"permissions": permissions,
	})
}

func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(refreshTokenCookieName); err == nil {
		_ = h.service.Logout(r.Context(), cookie.Value)
	}

	h.clearAuthCookies(w, r)
	h.rotateCSRF(w)
	response.SuccessMessage(w, "Logged out successfully")
}

func (h *Handler) LogoutAll(w http.ResponseWriter, r *http.Request) {
	claims, err := getClaimsFromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	if err := h.service.LogoutAll(r.Context(), claims.UserID); err != nil {
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	h.clearAuthCookies(w, r)
	response.SuccessMessage(w, "Logged out from all devices successfully")
}

func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	claims, err := getClaimsFromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	user, permissions, err := h.service.GetMe(r.Context(), claims.UserID)
	if err != nil {
		response.Error(w, http.StatusUnauthorized, err.Error())
		return
	}

	response.Success(w, map[string]interface{}{
		"user":        user,
		"permissions": permissions,
	})
}

func getClaimsFromContext(ctx context.Context) (*Claims, error) {
	return GetClaimsFromContext(ctx)
}

func SetClaimsInContext(ctx context.Context, claims *Claims) context.Context {
	return authctx.SetClaimsInContext(ctx, claims)
}

func GetClaimsFromContext(ctx context.Context) (*Claims, error) {
	c, err := authctx.GetClaimsFromContext(ctx)
	if err != nil {
		return nil, err
	}
	claims, ok := c.(*Claims)
	if !ok {
		return nil, ErrClaimsNotFound
	}
	return claims, nil
}

func ExtractAccessToken(r *http.Request) string {
	if cookie, err := r.Cookie(accessTokenCookieName); err == nil && cookie.Value != "" {
		return cookie.Value
	}
	authHeader := r.Header.Get("Authorization")
	if authHeader == "" {
		return ""
	}
	parts := strings.SplitN(authHeader, " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "bearer") {
		return ""
	}
	return parts[1]
}
