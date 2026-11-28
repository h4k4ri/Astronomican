package cloudinit

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"path"
	"strings"
	"time"

	"github.com/h4k4ri/astronomican/backend/internal/modules/nodes"
)

func (s *Service) resolveSSHAccess(ctx context.Context, nodeID string) (*nodes.SSHAccess, nodes.SSHSecrets, error) {
	if s.encryption == nil {
		return nil, nodes.SSHSecrets{}, errors.New("ssh encryption is not configured")
	}
	if s.nodesRepo == nil {
		return nil, nodes.SSHSecrets{}, errors.New("nodes repository is not configured")
	}

	access, err := s.nodesRepo.GetSSHAccessByNodeID(ctx, nodeID)
	if err != nil {
		return nil, nodes.SSHSecrets{}, err
	}
	if access == nil {
		return nil, nodes.SSHSecrets{}, errors.New("ssh access is not configured for this node")
	}
	if access.Host == "" {
		return nil, nodes.SSHSecrets{}, errors.New("ssh host is not configured for this node")
	}
	if access.Username == "" {
		return nil, nodes.SSHSecrets{}, errors.New("ssh username is not configured for this node")
	}

	secrets := nodes.SSHSecrets{}
	switch strings.ToLower(strings.TrimSpace(access.AuthType)) {
	case "password":
		if access.PasswordEncrypted == "" {
			return nil, nodes.SSHSecrets{}, errors.New("ssh password is not configured for this node")
		}
		password, err := s.encryption.Decrypt(access.PasswordEncrypted)
		if err != nil {
			return nil, nodes.SSHSecrets{}, fmt.Errorf("failed to decrypt ssh password: %w", err)
		}
		secrets.Password = password
	case "key":
		if access.PrivateKeyEncrypted == "" {
			return nil, nodes.SSHSecrets{}, errors.New("ssh private key is not configured for this node")
		}
		privateKey, err := s.encryption.Decrypt(access.PrivateKeyEncrypted)
		if err != nil {
			return nil, nodes.SSHSecrets{}, fmt.Errorf("failed to decrypt ssh private key: %w", err)
		}
		secrets.PrivateKey = privateKey
		if access.PassphraseEncrypted != "" {
			passphrase, err := s.encryption.Decrypt(access.PassphraseEncrypted)
			if err != nil {
				return nil, nodes.SSHSecrets{}, fmt.Errorf("failed to decrypt ssh passphrase: %w", err)
			}
			secrets.Passphrase = passphrase
		}
	default:
		return nil, nodes.SSHSecrets{}, errors.New("ssh auth_type must be password or key")
	}

	return access, secrets, nil
}

func (s *Service) runSSHCommand(ctx context.Context, access *nodes.SSHAccess, secrets nodes.SSHSecrets, command string) (string, error) {
	client, err := nodes.DialSSHClient(ctx, access, secrets, 20*time.Second, s.nodesRepo)
	if err != nil {
		return "", err
	}
	defer func() {
		_ = client.Close()
	}()

	session, err := client.NewSession()
	if err != nil {
		return "", fmt.Errorf("failed to create ssh session: %w", err)
	}
	defer func() {
		_ = session.Close()
	}()

	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			_ = session.Close()
		case <-done:
		}
	}()
	defer close(done)

	output, err := session.CombinedOutput(command)
	if err != nil {
		if len(output) > 0 {
			return string(output), fmt.Errorf("%w: %s", err, strings.TrimSpace(string(output)))
		}
		return "", err
	}
	return strings.TrimSpace(string(output)), nil
}

func shellQuote(value string) string {
	if value == "" {
		return "''"
	}
	return "'" + strings.ReplaceAll(value, "'", `'"'"'`) + "'"
}

func downloadFilenameFromURL(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	name := path.Base(parsed.Path)
	if name == "." || name == "/" || name == "" {
		return ""
	}
	return name
}

func normalizeDownloadPath(downloadPath, sourceURL string) string {
	downloadPath = strings.TrimSpace(downloadPath)
	if strings.HasSuffix(downloadPath, "/") {
		downloadPath += downloadFilenameFromURL(sourceURL)
	}
	return downloadPath
}
