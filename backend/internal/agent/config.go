// Package agent is the Astronomican node agent: it enrolls with Astronomican, keeps
// an mTLS gRPC stream open to it and runs image and VM jobs on the local
// Proxmox node. It must not import the backend's server-side packages.
package agent

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Version is set at build time (-ldflags "-X .../internal/agent.Version=...").
var Version = "dev"

const (
	DefaultConfigPath = "/etc/astronomican-agent/config.json"
	DefaultStateDir   = "/var/lib/astronomican-agent"
)

// Config is /etc/astronomican-agent/config.json.
type Config struct {
	// Server is the Astronomican agent gateway, host:port.
	Server string `json:"server"`
	// CAFingerprint pins the Astronomican agent CA ("sha256:<hex>").
	CAFingerprint string `json:"ca_fingerprint"`
	// NodeName is the Proxmox node name (default: short hostname).
	NodeName string `json:"node_name,omitempty"`
	// StateDir holds the key, certificates and the image cache.
	StateDir string `json:"state_dir,omitempty"`
	// PVEURL is the local Proxmox API (default https://127.0.0.1:8006).
	PVEURL string `json:"pve_url,omitempty"`
	// PVECAFile verifies the local API certificate (default /etc/pve/pve-root-ca.pem).
	PVECAFile string `json:"pve_ca_file,omitempty"`
	// PVETokenID is "user@realm!tokenname"; the secret is read from
	// PVETokenSecretFile (mode 0600).
	PVETokenID         string `json:"pve_token_id"`
	PVETokenSecretFile string `json:"pve_token_secret_file,omitempty"`
	// QMPath is the qm binary used for disk import (default /usr/sbin/qm).
	QMPath string `json:"qm_path,omitempty"`
	// AgentTokenFile holds the agent's bearer token (default
	// /etc/astronomican-agent/agent-token.secret, mode 0600; env
	// ASTRONOMICAN_AGENT_TOKEN_FILE overrides).
	AgentTokenFile string `json:"agent_token_file,omitempty"`
	// MaxConcurrentJobs bounds parallel jobs (default 2).
	MaxConcurrentJobs int `json:"max_concurrent_jobs,omitempty"`
}

func (c *Config) applyDefaults() {
	if c.StateDir == "" {
		c.StateDir = DefaultStateDir
	}
	if c.PVEURL == "" {
		c.PVEURL = "https://127.0.0.1:8006"
	}
	if c.PVECAFile == "" {
		c.PVECAFile = "/etc/pve/pve-root-ca.pem"
	}
	if c.PVETokenSecretFile == "" {
		c.PVETokenSecretFile = filepath.Join(filepath.Dir(DefaultConfigPath), "pve-token.secret")
	}
	if c.AgentTokenFile == "" {
		c.AgentTokenFile = DefaultTokenFile
	}
	if c.QMPath == "" {
		c.QMPath = "/usr/sbin/qm"
	}
	if c.MaxConcurrentJobs <= 0 {
		c.MaxConcurrentJobs = 2
	}
	if c.NodeName == "" {
		if h, err := os.Hostname(); err == nil {
			c.NodeName, _, _ = strings.Cut(h, ".")
		}
	}
}

// LoadConfig reads and validates the config file.
func LoadConfig(path string) (*Config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var c Config
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	c.applyDefaults()
	if c.Server == "" {
		return nil, errors.New("config: server is required")
	}
	if c.CAFingerprint == "" {
		return nil, errors.New("config: ca_fingerprint is required")
	}
	return &c, nil
}

// SaveConfig writes the config atomically (0600).
func SaveConfig(path string, c *Config) error {
	raw, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(path, append(raw, '\n'), 0o600)
}

// State file paths.
func (c *Config) keyPath() string     { return filepath.Join(c.StateDir, "agent.key") }
func (c *Config) certPath() string    { return filepath.Join(c.StateDir, "agent.crt") }
func (c *Config) caPath() string      { return filepath.Join(c.StateDir, "ca.crt") }
func (c *Config) agentIDPath() string { return filepath.Join(c.StateDir, "agent_id") }
func (c *Config) cacheDir() string    { return filepath.Join(c.StateDir, "images") }

// CacheDir is the image cache directory.
func (c *Config) CacheDir() string { return c.cacheDir() }

func writeFileAtomic(path string, data []byte, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if err := tmp.Chmod(mode); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}
