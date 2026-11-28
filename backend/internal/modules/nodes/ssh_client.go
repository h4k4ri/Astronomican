package nodes

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

type SSHSecrets struct {
	Password   string
	PrivateKey string
	Passphrase string
}

// ErrSSHHostKeyMismatch means the server presented a different key than the
// one pinned on first use: possible man-in-the-middle, or the host was
// reinstalled (then forget the pinned key explicitly).
var ErrSSHHostKeyMismatch = errors.New("ssh host key does not match the pinned key")

// HostKeyPinner persists the host key seen on the first connection.
type HostKeyPinner interface {
	RememberSSHHostKey(ctx context.Context, nodeID, hostKey, fingerprint string) error
}

// hostKeyCallback verifies the server key against the pinned one, or pins it
// when none is stored yet (trust on first use, like ~/.ssh/known_hosts).
func hostKeyCallback(ctx context.Context, access *SSHAccess, pinner HostKeyPinner) ssh.HostKeyCallback {
	return func(_ string, _ net.Addr, key ssh.PublicKey) error {
		fingerprint := ssh.FingerprintSHA256(key)
		if access.HostKey != "" {
			pinned, _, _, _, err := ssh.ParseAuthorizedKey([]byte(access.HostKey))
			if err != nil {
				return fmt.Errorf("invalid pinned ssh host key: %w", err)
			}
			if !bytes.Equal(pinned.Marshal(), key.Marshal()) {
				return fmt.Errorf("%w: expected %s, got %s", ErrSSHHostKeyMismatch, ssh.FingerprintSHA256(pinned), fingerprint)
			}
			return nil
		}
		if pinner == nil {
			return errors.New("no pinned ssh host key and no way to pin one")
		}
		authorized := string(bytes.TrimSpace(ssh.MarshalAuthorizedKey(key)))
		if err := pinner.RememberSSHHostKey(ctx, access.NodeID, authorized, fingerprint); err != nil {
			return err
		}
		access.HostKey = authorized
		access.HostKeyFingerprint = fingerprint
		return nil
	}
}

func DialSSHClient(ctx context.Context, access *SSHAccess, secrets SSHSecrets, timeout time.Duration, pinner HostKeyPinner) (*ssh.Client, error) {
	if access == nil {
		return nil, fmt.Errorf("ssh access is required")
	}
	if timeout <= 0 {
		timeout = 15 * time.Second
	}

	port := access.Port
	if port <= 0 {
		port = 22
	}
	addr := net.JoinHostPort(access.Host, strconv.Itoa(port))

	authMethods := make([]ssh.AuthMethod, 0, 2)
	switch strings.ToLower(strings.TrimSpace(access.AuthType)) {
	case "password":
		authMethods = append(authMethods,
			ssh.Password(secrets.Password),
			ssh.KeyboardInteractive(func(_ string, _ string, questions []string, _ []bool) ([]string, error) {
				answers := make([]string, len(questions))
				for i := range questions {
					answers[i] = secrets.Password
				}
				return answers, nil
			}),
		)
	case "key":
		var signer ssh.Signer
		var err error
		if strings.TrimSpace(secrets.Passphrase) != "" {
			signer, err = ssh.ParsePrivateKeyWithPassphrase([]byte(secrets.PrivateKey), []byte(secrets.Passphrase))
		} else {
			signer, err = ssh.ParsePrivateKey([]byte(secrets.PrivateKey))
		}
		if err != nil {
			return nil, fmt.Errorf("failed to parse ssh private key: %w", err)
		}
		authMethods = append(authMethods, ssh.PublicKeys(signer))
	default:
		return nil, fmt.Errorf("invalid ssh auth_type")
	}

	config := &ssh.ClientConfig{
		User:            access.Username,
		Auth:            authMethods,
		HostKeyCallback: hostKeyCallback(ctx, access, pinner),
		Timeout:         timeout,
	}

	return ssh.Dial("tcp", addr, config)
}
