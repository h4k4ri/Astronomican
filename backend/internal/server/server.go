package server

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/h4k4ri/astronomican/backend/internal/shared/config"
	"github.com/h4k4ri/astronomican/backend/internal/shared/logger"
	"github.com/h4k4ri/astronomican/backend/internal/shared/security"
)

type Server struct {
	srv     *http.Server
	handler http.Handler
	cfg     *config.Config
	log     *logger.Logger
}

func New(cfg *config.Config, router *Router) *Server {
	return &Server{
		handler: router.Setup(),
		cfg:     cfg,
		log:     logger.New(),
	}
}

func (s *Server) Start() error {
	addr := fmt.Sprintf("%s:%s", s.cfg.HTTPHost, s.cfg.HTTPPort)
	s.log.Info("Starting server on %s", addr)

	if err := security.EnsureSelfSignedCertificate(s.cfg.TLSCertFile, s.cfg.TLSKeyFile, s.cfg.TLSHost); err != nil {
		return fmt.Errorf("prepare tls certificate: %w", err)
	}

	s.srv = &http.Server{
		Addr:    addr,
		Handler: s.handler,
		// HTTPS only; HTTP/2 is negotiated via ALPN. No plaintext listener exists.
		TLSConfig: &tls.Config{
			MinVersion: tls.VersionTLS12,
		},
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 60 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	if err := s.srv.ListenAndServeTLS(s.cfg.TLSCertFile, s.cfg.TLSKeyFile); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("server failed: %w", err)
	}

	return nil
}

// Shutdown stops accepting connections and waits for in-flight requests.
func (s *Server) Shutdown(ctx context.Context) error {
	if s.srv == nil {
		return nil
	}
	return s.srv.Shutdown(ctx)
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.handler.ServeHTTP(w, r)
}
