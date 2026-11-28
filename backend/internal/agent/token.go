package agent

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"syscall"
)

// DefaultTokenFile holds the agent's own bearer token (written by enroll).
const DefaultTokenFile = "/etc/astronomican-agent/agent-token.secret"

// TokenFileEnv overrides agent_token_file.
const TokenFileEnv = "ASTRONOMICAN_AGENT_TOKEN_FILE"

const agentTokenPrefix = "psa_"

// TokenFile is the configured token file path.
func (c *Config) TokenFile() string {
	if v := strings.TrimSpace(os.Getenv(TokenFileEnv)); v != "" {
		return v
	}
	if c.AgentTokenFile != "" {
		return c.AgentTokenFile
	}
	return DefaultTokenFile
}

func validAgentToken(t string) bool {
	if !strings.HasPrefix(t, agentTokenPrefix) || len(t) < len(agentTokenPrefix)+43 || len(t) > 128 {
		return false
	}
	for _, r := range t[len(agentTokenPrefix):] {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
			return false
		}
	}
	return true
}

// ReadTokenFile reads the agent token, refusing a file that is missing,
// empty, not a regular file, not owned by this user, or readable/writable by
// group or others.
func ReadTokenFile(path string) (string, error) {
	st, err := os.Lstat(path)
	if err != nil {
		return "", fmt.Errorf("agent token file: %w", err)
	}
	if !st.Mode().IsRegular() {
		return "", fmt.Errorf("agent token file %s is not a regular file", path)
	}
	if st.Mode().Perm()&0o077 != 0 {
		return "", fmt.Errorf("agent token file %s has mode %#o; it must not be accessible by group or others (chmod 600)", path, st.Mode().Perm())
	}
	if sys, ok := st.Sys().(*syscall.Stat_t); ok && int(sys.Uid) != os.Geteuid() {
		return "", fmt.Errorf("agent token file %s must be owned by uid %d", path, os.Geteuid())
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("agent token file: %w", err)
	}
	tok := strings.TrimSpace(string(raw))
	if tok == "" {
		return "", fmt.Errorf("agent token file %s is empty", path)
	}
	if !validAgentToken(tok) {
		return "", fmt.Errorf("agent token file %s does not hold a valid agent token", path)
	}
	return tok, nil
}

// WriteTokenFile stores the token atomically with mode 0600.
func WriteTokenFile(path, token string) error {
	if !validAgentToken(token) {
		return errors.New("invalid agent token")
	}
	return writeFileAtomic(path, []byte(token+"\n"), 0o600)
}

// tokenCreds sends "authorization: Bearer <token>" on every RPC. The file is
// read per RPC, so a token dropped in by an operator is used on the next
// (re)connect without a restart.
type tokenCreds struct{ path string }

func (t tokenCreds) GetRequestMetadata(context.Context, ...string) (map[string]string, error) {
	tok, err := ReadTokenFile(t.path)
	if err != nil {
		return nil, err
	}
	return map[string]string{"authorization": "Bearer " + tok}, nil
}

// RequireTransportSecurity: the token is never sent without TLS.
func (tokenCreds) RequireTransportSecurity() bool { return true }
