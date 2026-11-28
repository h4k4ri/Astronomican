package agent

import (
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"

	agentv1 "github.com/h4k4ri/astronomican/backend/proto/agent/v1"
)

// Every field received from the server is validated here before it reaches
// the Proxmox API, a command line or the file system. Commands are always run
// with an argv (no shell), so validation is defence in depth, but a value
// that does not match is refused rather than "cleaned".

var (
	storageRe  = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9\-_.]{0,99}$`)
	bridgeRe   = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9\-_.]{0,15}$`)
	poolRe     = regexp.MustCompile(`^[A-Za-z0-9\-_]{1,64}$`)
	vmNameRe   = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9\-.]{0,61}[a-zA-Z0-9])?$`)
	volumeRe   = regexp.MustCompile(`^([a-zA-Z][a-zA-Z0-9\-_.]{0,99}):([A-Za-z0-9][A-Za-z0-9/._\-]{0,254})$`)
	fileNameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._\-+]{0,199}$`)
	ciUserRe   = regexp.MustCompile(`^[a-z_][a-z0-9_\-]{0,31}$`)
	hexRe      = regexp.MustCompile(`^[0-9a-f]+$`)
	ipCfgRe    = regexp.MustCompile(`^[A-Za-z0-9=,./:\-]{1,200}$`)
	sshKeyRe   = regexp.MustCompile(`^(ssh-(rsa|ed25519|dss)|ecdsa-sha2-nistp(256|384|521)|sk-(ssh-ed25519|ecdsa-sha2-nistp256)@openssh\.com) [A-Za-z0-9+/=]+( [^\r\n]{0,200})?$`)
)

const (
	minVMID = 100
	maxVMID = 999999999
)

func validVMID(v int32) error {
	if v < minVMID || v > maxVMID {
		return fmt.Errorf("vmid %d out of range", v)
	}
	return nil
}

func validStorage(s string) error {
	if !storageRe.MatchString(s) {
		return fmt.Errorf("invalid storage name %q", s)
	}
	return nil
}

func validBridge(s string) error {
	if !bridgeRe.MatchString(s) {
		return fmt.Errorf("invalid bridge %q", s)
	}
	return nil
}

func validVMName(s string) error {
	if !vmNameRe.MatchString(s) {
		return fmt.Errorf("invalid vm name %q (letters, digits, '-' and '.')", s)
	}
	return nil
}

func validVolume(s string) error {
	if !volumeRe.MatchString(s) || strings.Contains(s, "..") {
		return fmt.Errorf("invalid volume id %q", s)
	}
	return nil
}

// validFileName accepts a bare file name for the image cache.
func validFileName(s string) error {
	if !fileNameRe.MatchString(s) || strings.Contains(s, "..") {
		return fmt.Errorf("invalid file name %q", s)
	}
	return nil
}

// validURL accepts only absolute http(s) URLs with a host.
func validURL(raw string) (*url.URL, error) {
	if len(raw) > 2048 {
		return nil, errors.New("url too long")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("invalid url: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, errors.New("url must be http or https")
	}
	if u.Host == "" || u.Hostname() == "" {
		return nil, errors.New("url has no host")
	}
	if strings.ContainsAny(raw, " \t\r\n") {
		return nil, errors.New("url contains whitespace")
	}
	return u, nil
}

// parseChecksum returns algo ("sha256"/"sha512") and lower-case hex, or
// empty strings when no checksum was given.
func parseChecksum(c string) (string, string, error) {
	c = strings.ToLower(strings.TrimSpace(c))
	if c == "" {
		return "", "", nil
	}
	algo, h, ok := strings.Cut(c, ":")
	if !ok {
		return "", "", errors.New("checksum must be sha256:<hex> or sha512:<hex>")
	}
	want := map[string]int{"sha256": 64, "sha512": 128}[algo]
	if want == 0 || len(h) != want || !hexRe.MatchString(h) {
		return "", "", errors.New("checksum must be sha256:<64 hex> or sha512:<128 hex>")
	}
	return algo, h, nil
}

// confinedPath joins name to dir and makes sure the result stays inside dir,
// also after resolving symlinks of existing components.
func confinedPath(dir, name string) (string, error) {
	if err := validFileName(name); err != nil {
		return "", err
	}
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	p := filepath.Join(absDir, name)
	if filepath.Dir(p) != absDir {
		return "", fmt.Errorf("path escapes the cache dir")
	}
	if resolvedDir, err := filepath.EvalSymlinks(absDir); err == nil {
		if resolved, err := filepath.EvalSymlinks(p); err == nil && filepath.Dir(resolved) != resolvedDir {
			return "", fmt.Errorf("path escapes the cache dir")
		}
	}
	return p, nil
}

func validateDeploy(d *agentv1.VMDeploySpec) error {
	if d == nil {
		return errors.New("missing deploy spec")
	}
	if err := validVMID(d.GetVmid()); err != nil {
		return err
	}
	if err := validVMName(d.GetName()); err != nil {
		return err
	}
	if c := d.GetCpuCores(); c < 1 || c > 512 {
		return errors.New("cpu_cores out of range")
	}
	if m := d.GetMemoryMb(); m < 64 || m > 16*1024*1024 {
		return errors.New("memory_mb out of range")
	}
	if g := d.GetDiskGb(); g < 1 || g > 128*1024 {
		return errors.New("disk_gb out of range")
	}
	if err := validBridge(d.GetBridge()); err != nil {
		return err
	}
	if p := d.GetResourcePool(); p != "" && !poolRe.MatchString(p) {
		return fmt.Errorf("invalid resource pool %q", p)
	}
	if err := validStorage(d.GetTargetStorage()); err != nil {
		return err
	}
	if err := validVolume(d.GetSourceVolumeId()); err != nil {
		return err
	}
	if !ciUserRe.MatchString(d.GetCiUser()) {
		return fmt.Errorf("invalid cloud-init user %q", d.GetCiUser())
	}
	if pw := d.GetCiPassword(); len(pw) > 256 || strings.ContainsAny(pw, "\r\n\x00") {
		return errors.New("invalid cloud-init password")
	}
	if len(d.GetSshKeys()) > 64 {
		return errors.New("too many ssh keys")
	}
	for _, k := range d.GetSshKeys() {
		if !sshKeyRe.MatchString(strings.TrimSpace(k)) {
			return errors.New("invalid ssh public key")
		}
	}
	if err := validIPConfig(d.GetIpConfig()); err != nil {
		return err
	}
	return nil
}

// validIPConfig accepts PVE ipconfig syntax: ip=, gw=, ip6=, gw6= pairs.
func validIPConfig(s string) error {
	if !ipCfgRe.MatchString(s) {
		return fmt.Errorf("invalid ip config %q", s)
	}
	for _, part := range strings.Split(s, ",") {
		k, v, ok := strings.Cut(part, "=")
		if !ok || v == "" {
			return fmt.Errorf("invalid ip config %q", s)
		}
		switch k {
		case "ip", "gw", "ip6", "gw6":
		default:
			return fmt.Errorf("invalid ip config key %q", k)
		}
	}
	return nil
}

func validateTemplate(t *agentv1.TemplateCreateSpec) error {
	if t == nil {
		return errors.New("missing template spec")
	}
	if err := validVMID(t.GetVmid()); err != nil {
		return err
	}
	if err := validVMName(t.GetName()); err != nil {
		return err
	}
	if _, err := validURL(t.GetSourceUrl()); err != nil {
		return err
	}
	if _, _, err := parseChecksum(t.GetChecksum()); err != nil {
		return err
	}
	if t.GetFileName() != "" {
		if err := validFileName(t.GetFileName()); err != nil {
			return err
		}
	}
	if err := validStorage(t.GetTargetStorage()); err != nil {
		return err
	}
	if err := validBridge(t.GetBridge()); err != nil {
		return err
	}
	if c := t.GetCpuCores(); c < 1 || c > 512 {
		return errors.New("cpu_cores out of range")
	}
	if m := t.GetMemoryMb(); m < 64 || m > 16*1024*1024 {
		return errors.New("memory_mb out of range")
	}
	return nil
}
