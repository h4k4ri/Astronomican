package main

import (
	"context"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata" // robots schedule in a named zone even on minimal images

	"github.com/h4k4ri/astronomican/backend/internal/mcp"
	"github.com/h4k4ri/astronomican/backend/internal/modules/agents"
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
	"github.com/h4k4ri/astronomican/backend/internal/server"
	"github.com/h4k4ri/astronomican/backend/internal/shared/audit"
	"github.com/h4k4ri/astronomican/backend/internal/shared/authz"
	"github.com/h4k4ri/astronomican/backend/internal/shared/config"
	"github.com/h4k4ri/astronomican/backend/internal/shared/database"
	"github.com/h4k4ri/astronomican/backend/internal/shared/logger"
	"github.com/h4k4ri/astronomican/backend/internal/shared/security"
)

func main() {
	cfg := config.Load()

	log := logger.New()
	log.Info("Starting Astronomican API...")

	db, err := database.New(cfg.DatabaseURL)
	if err != nil {
		log.Fatal("Failed to connect to database: %v", err)
	}
	defer db.Close()

	log.Info("Connected to database")

	log.Info("Running migrations...")
	if err := db.RunMigrations("migrations"); err != nil {
		log.Fatal("Failed to run migrations: %v", err)
	}

	log.Info("Creating admin user if not exists...")
	authRepo := auth.NewRepository(db.Pool)
	if created, err := authRepo.EnsureAdminUser(context.Background()); err != nil {
		log.Fatal("Failed to ensure admin user: %v", err)
	} else if created {
		log.Warn("Default admin account created with the default password: change it now (Users > edit > new password)")
	}

	// RBAC enforcement for every route that uses authz.Require. Permissions are
	// cached briefly so role changes and revocations apply within the TTL.
	authz.SetDefault(authz.New(authRepo.GetUserPermissions, 30*time.Second))

	encryption := security.NewEncryption(cfg.EncryptionKey)

	// Single origin allowlist shared by CORS, CSRF and the WebSocket upgraders.
	allowedOrigins := security.NewOriginMatcher(security.ParseOriginList(cfg.CORSAllowedOrigins))
	csrf := security.NewCSRF(allowedOrigins, cfg.CookieDomain)

	// Proxmox module
	proxmoxRepo := proxmox.NewRepository(db.Pool)
	proxmoxService := proxmox.NewService(proxmoxRepo, encryption)
	proxmoxHandler := proxmox.NewHandler(proxmoxService)

	// Nodes module
	nodesRepo := nodes.NewRepository(db.Pool)
	nodesService := nodes.NewService(nodesRepo, proxmoxService, proxmoxRepo, encryption)
	nodesHandler := nodes.NewHandler(nodesService)
	nodesHandler.SetOriginChecker(allowedOrigins.AllowedRequestOrigin)

	// CloudInit module
	cloudinitRepo := cloudinit.NewRepository(db.Pool)
	cloudinitService := cloudinit.NewService(cloudinitRepo, nodesRepo, proxmoxRepo, proxmoxService, encryption)
	cloudinitHandler := cloudinit.NewHandler(cloudinitService)
	// Jobs run inside this process: whatever a previous run left in progress
	// can never finish, so close it instead of leaving it stuck forever.
	if err := cloudinitService.RecoverInterrupted(context.Background()); err != nil {
		log.Warn("Failed to recover interrupted cloud-init jobs: %v", err)
	}

	// Connect services
	proxmoxService.SetSyncNodesFunc(func(ctx context.Context, connID string) (any, error) {
		_, err := nodesService.SyncNodesFromProxmox(ctx, connID)
		return nil, err
	})

	// Sessions module
	sessionsRepo := sessions.NewRepository(db.Pool)
	sessionsUAParser := sessions.NewUAParser()
	sessionsService := sessions.NewService(sessionsRepo, sessionsUAParser)
	sessionsHandler := sessions.NewHandler(sessionsService)

	// Auth module
	// The JWT key is derived from the master key so tokens are not signed with
	// the same bytes that encrypt stored secrets.
	authService := auth.NewService(authRepo, sessionsService, security.DeriveKey(cfg.EncryptionKey, "astronomican/jwt/v1"))
	cookieCfg := auth.CookieConfig{
		Domain:   cfg.CookieDomain,
		SameSite: parseSameSiteEnv(cfg.CookieSameSite),
	}
	authHandler := auth.NewHandler(authService, cookieCfg)
	authHandler.SetCSRFIssuer(csrf.Issue)
	authHandler.SetLoginLimiter(security.NewLoginLimiter(15*time.Minute, 10, 30))

	// Users module
	usersRepo := users.NewRepository(db.Pool)
	usersService := users.NewService(usersRepo)
	usersService.SetSessionRevoker(authService.LogoutAll)
	usersHandler := users.NewHandler(usersService)

	// Roles module
	rolesRepo := roles.NewRepository(db.Pool)
	rolesService := roles.NewService(rolesRepo)
	rolesHandler := roles.NewHandler(rolesService)

	// Permissions module
	permissionsRepo := permissions.NewRepository(db.Pool)
	permissionsService := permissions.NewService(permissionsRepo)
	permissionsHandler := permissions.NewHandler(permissionsService)

	// Notifications module
	notificationsRepo := notifications.NewRepository(db.Pool)
	notificationsService := notifications.NewService(notificationsRepo)
	notificationsHandler := notifications.NewHandler(notificationsService)
	notifications.SetGlobalHandler(notificationsHandler)

	// Panels module
	panelsRepo := panels.NewRepository(db.Pool)
	panelsService := panels.NewService(panelsRepo)
	panelsHandler := panels.NewHandler(panelsService)

	// Integrations module
	integrationsRepo := integrations.NewRepository(db)
	integrationsService := integrations.NewService(integrationsRepo)
	integrationsHandler := integrations.NewHandler(integrationsService)

	auditStore := audit.NewStore(db.Pool)

	// Robots module: read-only health checks, scheduled in the background.
	robotsRepo := robots.NewRepository(db.Pool)
	robotsService := robots.NewService(robotsRepo, proxmoxRepo, encryption, log, robots.Options{
		Slack: integrationsService,
		InApp: func(ctx context.Context, userID, title, message, typ string) error {
			_, err := notificationsService.CreateForUser(ctx, userID, title, message, typ)
			return err
		},
		Audit:         auditStore,
		Location:      robotsLocation(log),
		ClientTimeout: time.Duration(cfg.HTTPClientTimeoutSeconds) * time.Second,
	})
	robotsHandler := robots.NewHandler(robotsService)

	// Geocoding module
	geocodingService := geocoding.NewService()
	geocodingHandler := geocoding.NewHandler(geocodingService)

	// Proxmox actions (every state change goes through this audited engine)
	pveActionsHandler := pveactions.NewHandler(proxmoxRepo, nodesRepo, encryption, auditStore,
		time.Duration(cfg.HTTPClientTimeoutSeconds)*time.Second)

	mcpAdminHandler := mcpadmin.NewHandler(mcp.NewStore(db.Pool, encryption))

	router := server.NewRouter(
		cfg,
		csrf,
		authHandler,
		authService,
		sessionsHandler,
		cloudinitHandler,
		proxmoxHandler,
		nodesHandler,
		usersHandler,
		rolesHandler,
		permissionsHandler,
		notificationsHandler,
		panelsHandler,
		integrationsHandler,
		robotsHandler,
		geocodingHandler,
		pveActionsHandler,
		auditStore,
		mcpAdminHandler,
	)
	// Proxmox Backup Server: connections + audited action engine.
	pbsService := pbs.NewService(pbs.NewRepository(db.Pool), encryption,
		time.Duration(cfg.HTTPClientTimeoutSeconds)*time.Second)
	router.SetPBSHandlers(pbs.NewHandler(pbsService),
		pbsactions.NewHandler(pbsService, auditStore, time.Duration(cfg.HTTPClientTimeoutSeconds)*time.Second))

	// Node agents: mTLS gRPC gateway (AGENT_GRPC_PORT); cloud-init image and
	// deploy jobs run through a node's agent when it is online, else via SSH.
	agentsModule, err := agents.NewModule(context.Background(), db.Pool, encryption, auditStore, agents.ConfigFromEnv(cfg.TLSHost, cfg.EncryptionKey))
	if err != nil {
		log.Fatal("Failed to start the agents module: %v", err)
	}
	cloudinitService.SetAgentRunner(agentsModule.Runner())
	router.AddModule(agentsModule.Handler())

	srv := server.New(cfg, router)

	appCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	schedulerDone := make(chan struct{})
	go func() {
		defer close(schedulerDone)
		robots.NewScheduler(robotsService).Run(appCtx)
	}()

	go func() {
		if err := agentsModule.Serve(appCtx); err != nil {
			log.Error("%v", err)
		}
	}()

	serverErr := make(chan error, 1)
	go func() {
		log.Info("Server listening on port %s", cfg.HTTPPort)
		serverErr <- srv.Start()
	}()

	select {
	case err := <-serverErr:
		if err != nil {
			log.Fatal("Server failed: %v", err)
		}
	case <-appCtx.Done():
		log.Info("Shutting down...")
	}
	stop()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
	<-schedulerDone
	robotsService.Wait(shutdownCtx)
}

// robotsLocation is the time zone robot cron expressions are evaluated in
// (ROBOTS_TIMEZONE, default America/Sao_Paulo).
func robotsLocation(log *logger.Logger) *time.Location {
	name := os.Getenv("ROBOTS_TIMEZONE")
	if name == "" {
		name = "America/Sao_Paulo"
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		log.Warn("ROBOTS_TIMEZONE %q inválido, usando o fuso local: %v", name, err)
		return time.Local
	}
	return loc
}

func parseSameSiteEnv(s string) http.SameSite {
	switch s {
	case "Strict":
		return http.SameSiteStrictMode
	case "None":
		return http.SameSiteNoneMode
	default:
		return http.SameSiteLaxMode
	}
}
