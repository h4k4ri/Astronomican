// Command mcp is Astronomican's read-only MCP server (Streamable HTTP over HTTPS).
//
//	mcp [serve]                                    run the server
//	mcp token create --email E --name N [--ttl D]  issue a bearer token (printed once)
//	mcp token list                                 list tokens
//	mcp token revoke --id ID                       revoke a token
//	mcp connection enable --id ID --token-id T     expose a connection; reads the
//	                                               PVE token secret from stdin
//	mcp connection disable --id ID                 stop exposing a connection
//
// The binary links only the read-only Proxmox client (internal/shared/pveread).
// It refuses to start unless MCP_READONLY is unset or "true".
package main

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	astronomicanmcp "github.com/h4k4ri/astronomican/backend/internal/mcp"
	"github.com/h4k4ri/astronomican/backend/internal/shared/config"
	"github.com/h4k4ri/astronomican/backend/internal/shared/database"
	"github.com/h4k4ri/astronomican/backend/internal/shared/logger"
	"github.com/h4k4ri/astronomican/backend/internal/shared/pveread"
	"github.com/h4k4ri/astronomican/backend/internal/shared/security"
)

func main() {
	log := logger.New()

	if v := os.Getenv("MCP_READONLY"); v != "" && v != "true" {
		log.Fatal("MCP_READONLY=%q: this server is read-only by construction and cannot run in any other mode", v)
	}

	cfg := config.Load()
	db, err := database.New(cfg.DatabaseURL)
	if err != nil {
		log.Fatal("connect database: %v", err)
	}
	defer db.Close()
	store := astronomicanmcp.NewStore(db.Pool, security.NewEncryption(cfg.EncryptionKey))

	args := os.Args[1:]
	if len(args) == 0 || args[0] == "serve" {
		if err := serve(cfg, store, log); err != nil {
			log.Fatal("%v", err)
		}
		return
	}
	if err := admin(context.Background(), store, args); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func serve(cfg *config.Config, store *astronomicanmcp.Store, log *logger.Logger) error {
	host := getenv("MCP_HTTP_HOST", "0.0.0.0")
	port := getenv("MCP_HTTP_PORT", "8920")
	certFile := getenv("MCP_TLS_CERT_FILE", cfg.TLSCertFile)
	keyFile := getenv("MCP_TLS_KEY_FILE", cfg.TLSKeyFile)
	perMinute := 120
	if v := os.Getenv("MCP_RATE_LIMIT_PER_MINUTE"); v != "" {
		if _, err := fmt.Sscan(v, &perMinute); err != nil {
			return fmt.Errorf("MCP_RATE_LIMIT_PER_MINUTE: %w", err)
		}
	}

	if err := security.EnsureSelfSignedCertificate(certFile, keyFile, cfg.TLSHost); err != nil {
		return fmt.Errorf("prepare tls certificate: %w", err)
	}

	timeout := time.Duration(cfg.HTTPClientTimeoutSeconds) * time.Second
	newClient := func(c *astronomicanmcp.Connection) (astronomicanmcp.Reader, error) {
		return pveread.New(c.APIURL, c.TokenID, c.TokenSecret, c.Fingerprint, timeout)
	}

	tools := astronomicanmcp.NewTools(store, newClient, log)
	handler := astronomicanmcp.NewHTTPHandler(astronomicanmcp.NewMCPServer(tools), store.VerifyToken, astronomicanmcp.HTTPOptions{
		AllowedOrigins:    security.ParseOriginList(os.Getenv("MCP_ALLOWED_ORIGINS")),
		RequestsPerMinute: perMinute,
	})

	mux := http.NewServeMux()
	mux.Handle("/mcp", handler)
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok","readonly":true}`))
	})

	srv := &http.Server{
		Addr:              host + ":" + port,
		Handler:           mux,
		TLSConfig:         &tls.Config{MinVersion: tls.VersionTLS12},
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	log.Info("Astronomican MCP (read-only) listening on https://%s/mcp with %d tools", srv.Addr, len(tools.Names()))
	return srv.ListenAndServeTLS(certFile, keyFile)
}

func admin(ctx context.Context, store *astronomicanmcp.Store, args []string) error {
	if len(args) < 2 {
		return errors.New("usage: mcp token|connection <command> [flags]")
	}
	fs := flag.NewFlagSet(args[0]+" "+args[1], flag.ContinueOnError)
	email := fs.String("email", "", "user email")
	name := fs.String("name", "", "token name")
	ttl := fs.Duration("ttl", 30*24*time.Hour, "token lifetime")
	id := fs.String("id", "", "token or connection id")
	tokenID := fs.String("token-id", "", "dedicated PVE API token id (user@realm!name) with the PVEAuditor role")
	if err := fs.Parse(args[2:]); err != nil {
		return err
	}

	switch args[0] + " " + args[1] {
	case "token create":
		if *email == "" || *name == "" {
			return errors.New("--email and --name are required")
		}
		token, info, err := store.CreateToken(ctx, *email, *name, *ttl)
		if err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "Token %s for %s expires %s. It is shown only once:\n", info.ID, info.Email, info.ExpiresAt.Format(time.RFC3339))
		fmt.Println(token)
		return nil
	case "token list":
		tokens, err := store.ListTokens(ctx)
		if err != nil {
			return err
		}
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(tokens)
	case "token revoke":
		if *id == "" {
			return errors.New("--id is required")
		}
		return store.RevokeToken(ctx, *id)
	case "connection enable":
		if *id == "" || *tokenID == "" {
			return errors.New("--id and --token-id are required; the token secret is read from stdin")
		}
		fmt.Fprintln(os.Stderr, "PVE token secret (stdin):")
		secret, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if err != nil && secret == "" {
			return fmt.Errorf("read secret: %w", err)
		}
		secret = strings.TrimSpace(secret)
		if secret == "" {
			return errors.New("empty token secret")
		}
		return store.EnableConnection(ctx, *id, *tokenID, secret)
	case "connection disable":
		if *id == "" {
			return errors.New("--id is required")
		}
		return store.DisableConnection(ctx, *id)
	}
	return fmt.Errorf("unknown command %q", args[0]+" "+args[1])
}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
