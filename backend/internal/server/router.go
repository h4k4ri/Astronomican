package server

import (
	"net"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/h4k4ri/astronomican/backend/internal/modules/auth"
	"github.com/h4k4ri/astronomican/backend/internal/modules/cloudinit"
	"github.com/h4k4ri/astronomican/backend/internal/modules/geocoding"
	"github.com/h4k4ri/astronomican/backend/internal/modules/integrations"
	"github.com/h4k4ri/astronomican/backend/internal/modules/mcpadmin"
	"github.com/h4k4ri/astronomican/backend/internal/modules/nodes"
	"github.com/h4k4ri/astronomican/backend/internal/modules/notifications"
	"github.com/h4k4ri/astronomican/backend/internal/modules/panels"
	"github.com/h4k4ri/astronomican/backend/internal/modules/pbs"
	"github.com/h4k4ri/astronomican/backend/internal/modules/pbsactions"
	"github.com/h4k4ri/astronomican/backend/internal/modules/permissions"
	"github.com/h4k4ri/astronomican/backend/internal/modules/proxmox"
	"github.com/h4k4ri/astronomican/backend/internal/modules/pveactions"
	"github.com/h4k4ri/astronomican/backend/internal/modules/robots"
	"github.com/h4k4ri/astronomican/backend/internal/modules/roles"
	"github.com/h4k4ri/astronomican/backend/internal/modules/sessions"
	"github.com/h4k4ri/astronomican/backend/internal/modules/users"
	"github.com/h4k4ri/astronomican/backend/internal/shared/audit"
	"github.com/h4k4ri/astronomican/backend/internal/shared/authz"
	"github.com/h4k4ri/astronomican/backend/internal/shared/config"
	"github.com/h4k4ri/astronomican/backend/internal/shared/logger"
	"github.com/h4k4ri/astronomican/backend/internal/shared/response"
	"github.com/h4k4ri/astronomican/backend/internal/shared/security"
)

type Router struct {
	mux                  *chi.Mux
	trustedProxies       []*net.IPNet
	allowedOrigins       []string
	csrf                 *security.CSRF
	logger               *logger.Logger
	authHandler          *auth.Handler
	authService          *auth.Service
	sessionsHandler      *sessions.Handler
	cloudinitHandler     *cloudinit.Handler
	proxmoxHandler       *proxmox.Handler
	nodesHandler         *nodes.Handler
	usersHandler         *users.Handler
	rolesHandler         *roles.Handler
	permissionsHandler   *permissions.Handler
	notificationsHandler *notifications.Handler
	panelsHandler        *panels.Handler
	integrationsHandler  *integrations.Handler
	robotsHandler        *robots.Handler
	geocodingHandler     *geocoding.Handler
	pveActionsHandler    *pveactions.Handler
	auditStore           *audit.Store
	mcpAdminHandler      *mcpadmin.Handler
	// Proxmox Backup Server (set with SetPBSHandlers).
	pbsHandler        *pbs.Handler
	pbsActionsHandler *pbsactions.Handler
	// Extra modules registered with AddModule (e.g. agents).
	modules []RouteModule
}

// RouteModule is a module that mounts its own routes: RegisterRoutes inside
// the authenticated /api/v1 group, RegisterPublicRoutes under /api/v1
// without authentication (CSRF still applies to unsafe methods).
type RouteModule interface {
	RegisterRoutes(chi.Router)
	RegisterPublicRoutes(chi.Router)
}

// AddModule registers a RouteModule. Call before Setup.
func (r *Router) AddModule(m RouteModule) { r.modules = append(r.modules, m) }

// SetPBSHandlers enables the /pbs routes (connections, action engine,
// generic read). Call before Setup.
func (r *Router) SetPBSHandlers(conns *pbs.Handler, actions *pbsactions.Handler) {
	r.pbsHandler = conns
	r.pbsActionsHandler = actions
}

func NewRouter(
	cfg *config.Config,
	csrf *security.CSRF,
	authHandler *auth.Handler,
	authService *auth.Service,
	sessionsHandler *sessions.Handler,
	cloudinitHandler *cloudinit.Handler,
	proxmoxHandler *proxmox.Handler,
	nodesHandler *nodes.Handler,
	usersHandler *users.Handler,
	rolesHandler *roles.Handler,
	permissionsHandler *permissions.Handler,
	notificationsHandler *notifications.Handler,
	panelsHandler *panels.Handler,
	integrationsHandler *integrations.Handler,
	robotsHandler *robots.Handler,
	geocodingHandler *geocoding.Handler,
	pveActionsHandler *pveactions.Handler,
	auditStore *audit.Store,
	mcpAdminHandler *mcpadmin.Handler,
) *Router {
	mux := chi.NewRouter()

	origins := security.ParseOriginList(cfg.CORSAllowedOrigins)

	return &Router{
		mux:                  mux,
		allowedOrigins:       origins,
		trustedProxies:       security.ParseTrustedProxies(cfg.TrustedProxies),
		csrf:                 csrf,
		logger:               logger.New(),
		authHandler:          authHandler,
		authService:          authService,
		sessionsHandler:      sessionsHandler,
		cloudinitHandler:     cloudinitHandler,
		proxmoxHandler:       proxmoxHandler,
		nodesHandler:         nodesHandler,
		usersHandler:         usersHandler,
		rolesHandler:         rolesHandler,
		permissionsHandler:   permissionsHandler,
		notificationsHandler: notificationsHandler,
		panelsHandler:        panelsHandler,
		integrationsHandler:  integrationsHandler,
		robotsHandler:        robotsHandler,
		geocodingHandler:     geocodingHandler,
		pveActionsHandler:    pveActionsHandler,
		auditStore:           auditStore,
		mcpAdminHandler:      mcpAdminHandler,
	}
}

func (r *Router) Setup() http.Handler {
	r.setupMiddleware()
	r.setupRoutes()
	return r.mux
}

func (r *Router) setupMiddleware() {
	r.mux.Use(middleware.RequestID)
	// Not chi's RealIP: it trusts X-Forwarded-For from any client.
	r.mux.Use(security.TrustedRealIP(r.trustedProxies))
	r.mux.Use(middleware.Logger)
	r.mux.Use(middleware.Recoverer)
	r.mux.Use(middleware.NoCache)
	r.mux.Use(security.SecurityHeadersMiddleware())

	r.mux.Use(cors.Handler(cors.Options{
		AllowedOrigins:   r.allowedOrigins,
		AllowedMethods:   []string{"GET", "POST", "PUT", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Content-Type", "Authorization", "Accept", "Origin", "X-Requested-With", security.CSRFHeaderName},
		ExposedHeaders:   []string{"Content-Length"},
		AllowCredentials: true,
		MaxAge:           600,
	}))
}

func (r *Router) setupRoutes() {
	r.mux.Get("/health", r.healthCheck)

	r.mux.Route("/api/v1", func(api chi.Router) {
		// CSRF protection for every unsafe request under /api/v1, including the
		// public login/refresh endpoints.
		api.Use(r.csrf.Middleware)
		// Every mutating request is audited; Proxmox actions are audited by the
		// action engine itself, with the resolved path and redacted params.
		if r.auditStore != nil {
			api.Use(audit.Middleware(r.auditStore, "/actions/"))
		}

		// Auth routes (public)
		api.Route("/auth", func(ar chi.Router) {
			ar.Get("/csrf", r.csrf.TokenHandler)
			ar.Post("/login", r.authHandler.Login)
			ar.Post("/refresh", r.authHandler.Refresh)
			ar.With(authMiddleware(r.authService)).Group(func(ag chi.Router) {
				ag.Post("/logout", r.authHandler.Logout)
				ag.Post("/logout-all", r.authHandler.LogoutAll)
				ag.Get("/me", r.authHandler.Me)
				ag.Route("/sessions", func(sr chi.Router) {
					if r.sessionsHandler != nil {
						r.sessionsHandler.RegisterRoutes(sr)
					}
				})
			})
		})

		// Public routes of extra modules
		for _, m := range r.modules {
			m.RegisterPublicRoutes(api)
		}

		// Protected routes
		api.Group(func(pg chi.Router) {
			pg.Use(authMiddleware(r.authService))

			for _, m := range r.modules {
				m.RegisterRoutes(pg)
			}

			// Console/shell websockets: the handshake carries the session cookie
			// and a one-time ticket (issued by the permission-checked session
			// endpoints) in the Sec-WebSocket-Protocol header.
			pg.Get("/nodes/{id}/qemu/{vmid}/vnc-websocket", r.nodesHandler.VMConsoleWebSocket)
			pg.Get("/nodes/{id}/vncshell-websocket", r.nodesHandler.NodeShellWebSocket)

			// Proxmox routes
			pg.Route("/proxmox", func(pr chi.Router) {
				r.proxmoxHandler.RegisterRoutes(pr)
				if r.pveActionsHandler != nil {
					r.pveActionsHandler.RegisterConnectionRoutes(pr)
				}
				pr.With(authz.Require("connections.read")).Get("/connections/{id}/nodes", r.nodesHandler.GetNodesByConnection)
			})

			if r.cloudinitHandler != nil {
				r.cloudinitHandler.RegisterRoutes(pg)
			}

			// Nodes routes
			pg.Route("/nodes", func(nr chi.Router) {
				r.nodesHandler.RegisterRoutes(nr)
				if r.pveActionsHandler != nil {
					r.pveActionsHandler.RegisterNodeRoutes(nr)
				}
			})

			// Users routes
			pg.Route("/users", func(ur chi.Router) {
				r.usersHandler.RegisterRoutes(ur)
			})

			// Roles routes
			pg.Route("/roles", func(rr chi.Router) {
				r.rolesHandler.RegisterRoutes(rr)
			})

			// Permissions routes
			pg.Route("/permissions", func(pr chi.Router) {
				r.permissionsHandler.RegisterRoutes(pr)
			})

			// Notifications routes
			pg.Route("/notifications", func(nr chi.Router) {
				r.notificationsHandler.RegisterRoutes(nr)
			})

			// Panels routes
			pg.Route("/panels", func(pr chi.Router) {
				r.panelsHandler.RegisterRoutes(pr)
			})

			// Integrations routes
			pg.Route("/integrations", func(ir chi.Router) {
				r.integrationsHandler.RegisterRoutes(ir)
			})

			// Robots routes
			pg.Route("/robots", func(rr chi.Router) {
				r.robotsHandler.RegisterRoutes(rr)
			})

			// Audit trail
			if r.pveActionsHandler != nil {
				pg.Route("/audit", func(ar chi.Router) {
					r.pveActionsHandler.RegisterAuditRoutes(ar)
				})
			}

			// MCP administration
			if r.mcpAdminHandler != nil {
				pg.Route("/mcp", func(mr chi.Router) {
					r.mcpAdminHandler.RegisterRoutes(mr)
				})
			}

			// Geocoding routes
			if r.geocodingHandler != nil {
				pg.Route("/geocoding", func(gr chi.Router) {
					r.geocodingHandler.RegisterRoutes(gr)
				})
			}

			// Proxmox Backup Server routes
			if r.pbsHandler != nil {
				pg.Route("/pbs", func(br chi.Router) {
					r.pbsHandler.RegisterRoutes(br)
					if r.pbsActionsHandler != nil {
						r.pbsActionsHandler.RegisterRoutes(br)
					}
				})
			}
		})
	})
}

func authMiddleware(authService *auth.Service) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token := auth.ExtractAccessToken(r)
			if token == "" {
				response.Error(w, http.StatusUnauthorized, "Authentication required")
				return
			}

			claims, err := authService.ValidateAccessToken(token)
			if err != nil {
				response.Error(w, http.StatusUnauthorized, "Invalid or expired token")
				return
			}

			active, err := authService.IsUserActive(r.Context(), claims.UserID)
			if err != nil {
				response.Error(w, http.StatusInternalServerError, "Failed to verify account status")
				return
			}
			if !active {
				response.Error(w, http.StatusUnauthorized, "Invalid or expired token")
				return
			}

			audit.SetUser(r.Context(), claims.UserID)
			ctx := auth.SetClaimsInContext(r.Context(), claims)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func (r *Router) healthCheck(w http.ResponseWriter, req *http.Request) {
	response.Success(w, map[string]string{
		"status":  "ok",
		"app":     "astronomican",
		"version": "1.0.0",
	})
}
