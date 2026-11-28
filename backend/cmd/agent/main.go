// Command astronomican-agent runs on a Proxmox node. It dials out to Astronomican
// over mTLS (gRPC) and runs image and VM deploy jobs locally.
//
//	astronomican-agent enroll --server host:8911 --token pxa_... --ca-fingerprint sha256:...
//	astronomican-agent run
//	astronomican-agent version
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/h4k4ri/astronomican/backend/internal/agent"
)

func usage() {
	fmt.Fprintf(os.Stderr, `usage:
  astronomican-agent enroll --server HOST:PORT --token TOKEN --ca-fingerprint sha256:HEX [--pve-token-id ID] [--node-name NAME] [--config PATH]
  astronomican-agent run [--config PATH]
  astronomican-agent version
`)
}

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "enroll":
		err = enroll(os.Args[2:])
	case "run":
		err = run(os.Args[2:])
	case "version", "--version", "-v":
		fmt.Println("astronomican-agent", agent.Version)
	case "help", "-h", "--help":
		usage()
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "astronomican-agent:", err)
		if errors.Is(err, agent.ErrRevoked) {
			os.Exit(3) // systemd: RestartPreventExitStatus=3
		}
		os.Exit(1)
	}
}

func enroll(args []string) error {
	fl := flag.NewFlagSet("enroll", flag.ExitOnError)
	server := fl.String("server", "", "Astronomican agent gateway host:port")
	token := fl.String("token", "", "one-time enrollment token")
	fp := fl.String("ca-fingerprint", "", "pinned Astronomican agent CA fingerprint (sha256:...)")
	cfgPath := fl.String("config", agent.DefaultConfigPath, "config file to write")
	nodeName := fl.String("node-name", "", "Proxmox node name (default: short hostname)")
	stateDir := fl.String("state-dir", "", "state directory (default "+agent.DefaultStateDir+")")
	pveTokenID := fl.String("pve-token-id", "", "local PVE API token id (user@realm!name)")
	_ = fl.Parse(args)
	if *server == "" || *token == "" || *fp == "" {
		fl.Usage()
		return errors.New("--server, --token and --ca-fingerprint are required")
	}
	// Keep fields of an existing config (e.g. written by install.sh).
	cfg := &agent.Config{}
	if existing, err := agent.LoadConfig(*cfgPath); err == nil {
		cfg = existing
	} else if !errors.Is(err, fs.ErrNotExist) && !strings.Contains(err.Error(), "is required") {
		return err
	}
	cfg.Server = *server
	cfg.CAFingerprint = *fp
	if *nodeName != "" {
		cfg.NodeName = *nodeName
	}
	if *stateDir != "" {
		cfg.StateDir = *stateDir
	}
	if *pveTokenID != "" {
		cfg.PVETokenID = *pveTokenID
	}
	if err := agent.SaveConfig(*cfgPath, cfg); err != nil {
		return err
	}
	cfg, err := agent.LoadConfig(*cfgPath)
	if err != nil {
		return err
	}
	host, _ := os.Hostname()
	id, err := agent.Enroll(context.Background(), cfg, agent.EnrollOptions{
		Server: cfg.Server, Token: *token, CAFingerprint: cfg.CAFingerprint, NodeName: cfg.NodeName, Hostname: host,
	})
	if err != nil {
		return err
	}
	fmt.Printf("enrolled as agent %s (node %s); agent token stored in %s (0600)\nstart it with: systemctl enable --now astronomican-agent\n", id, cfg.NodeName, cfg.TokenFile())
	return nil
}

func run(args []string) error {
	fl := flag.NewFlagSet("run", flag.ExitOnError)
	cfgPath := fl.String("config", agent.DefaultConfigPath, "config file")
	_ = fl.Parse(args)
	cfg, err := agent.LoadConfig(*cfgPath)
	if err != nil {
		return err
	}
	logger := log.New(os.Stderr, "", log.LstdFlags)
	// Refuse to start without a usable token (missing, empty, or readable by
	// group/others).
	if _, err := agent.ReadTokenFile(cfg.TokenFile()); err != nil {
		return err
	}
	pve, err := agent.NewPVEClient(cfg)
	if err != nil {
		return err
	}
	cache, err := agent.NewImageCache(cfg.CacheDir())
	if err != nil {
		return err
	}
	exec := agent.NewExecutor(cfg, pve, cache)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	logger.Printf("astronomican-agent %s starting (node %s, server %s)", agent.Version, cfg.NodeName, cfg.Server)
	return (&agent.Agent{Cfg: cfg, Exec: exec, Log: logger}).Run(ctx)
}
