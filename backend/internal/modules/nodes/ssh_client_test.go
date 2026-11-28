package nodes

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"net"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/ssh"
)

type memPinner struct {
	key, fp string
	calls   int
}

func (m *memPinner) RememberSSHHostKey(ctx context.Context, nodeID, hostKey, fingerprint string) error {
	m.calls++
	if m.key == "" {
		m.key, m.fp = hostKey, fingerprint
	}
	return nil
}

// startSSHServer accepts password "pw" and closes after the handshake.
func startSSHServer(t *testing.T) (host string, port int, fingerprint string) {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	require.NoError(t, err)
	signer, err := ssh.NewSignerFromKey(priv)
	require.NoError(t, err)

	cfg := &ssh.ServerConfig{PasswordCallback: func(c ssh.ConnMetadata, pw []byte) (*ssh.Permissions, error) {
		if string(pw) == "pw" {
			return nil, nil
		}
		return nil, assert.AnError
	}}
	cfg.AddHostKey(signer)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				sc, chans, reqs, err := ssh.NewServerConn(c, cfg)
				if err != nil {
					c.Close()
					return
				}
				go ssh.DiscardRequests(reqs)
				go func() {
					for ch := range chans {
						ch.Reject(ssh.Prohibited, "test")
					}
				}()
				sc.Close()
			}()
		}
	}()
	h, p, _ := net.SplitHostPort(ln.Addr().String())
	pn, _ := strconv.Atoi(p)
	return h, pn, ssh.FingerprintSHA256(signer.PublicKey())
}

func dial(access *SSHAccess, pinner HostKeyPinner) error {
	c, err := DialSSHClient(context.Background(), access, SSHSecrets{Password: "pw"}, 5*time.Second, pinner)
	if err == nil {
		c.Close()
	}
	return err
}

func TestSSHHostKeyTrustOnFirstUse(t *testing.T) {
	host, port, fp := startSSHServer(t)
	pinner := &memPinner{}
	access := &SSHAccess{NodeID: "n1", Host: host, Port: port, Username: "root", AuthType: "password"}

	require.NoError(t, dial(access, pinner))
	assert.Equal(t, 1, pinner.calls)
	assert.Equal(t, fp, pinner.fp)

	// Next connection, loaded from the store with the pinned key.
	again := &SSHAccess{NodeID: "n1", Host: host, Port: port, Username: "root", AuthType: "password", HostKey: pinner.key}
	require.NoError(t, dial(again, pinner))
	assert.Equal(t, 1, pinner.calls, "a pinned key must not be re-pinned")
}

func TestSSHHostKeyMismatchIsRefused(t *testing.T) {
	hostA, portA, _ := startSSHServer(t)
	pinner := &memPinner{}
	require.NoError(t, dial(&SSHAccess{NodeID: "n1", Host: hostA, Port: portA, Username: "root", AuthType: "password"}, pinner))

	// Same pinned key, but a different server (e.g. a MITM) answers.
	hostB, portB, fpB := startSSHServer(t)
	err := dial(&SSHAccess{NodeID: "n1", Host: hostB, Port: portB, Username: "root", AuthType: "password", HostKey: pinner.key}, pinner)
	require.Error(t, err)
	assert.ErrorIs(t, err, ErrSSHHostKeyMismatch)
	assert.Contains(t, err.Error(), fpB)
}

func TestSSHWithoutPinAndNoPinnerIsRefused(t *testing.T) {
	host, port, _ := startSSHServer(t)
	require.Error(t, dial(&SSHAccess{NodeID: "n1", Host: host, Port: port, Username: "root", AuthType: "password"}, nil))
}
