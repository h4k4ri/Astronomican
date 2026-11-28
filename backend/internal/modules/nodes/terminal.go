package nodes

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

// CreateNodeShellSession issues a one-time ticket for the node shell websocket.
func (s *Service) CreateNodeShellSession(nodeID, userID string) (*NodeShellSession, error) {
	ticket, expiresAt, err := s.wsTickets.issue(wsTicket{
		kind:   wsTicketNodeShell,
		userID: userID,
		nodeID: nodeID,
	})
	if err != nil {
		return nil, fmt.Errorf("failed to issue shell ticket: %w", err)
	}

	return &NodeShellSession{
		WebSocketPath: fmt.Sprintf("/api/v1/nodes/%s/vncshell-websocket", nodeID),
		Ticket:        ticket,
		ExpiresAt:     expiresAt,
	}, nil
}

type sshAccessSecrets struct {
	access     *SSHAccess
	password   string
	privateKey string
	passphrase string
}

func (s *Service) getDecryptedSSHAccess(ctx context.Context, nodeID string) (*sshAccessSecrets, error) {
	node, err := s.repo.GetByID(ctx, nodeID)
	if err != nil {
		return nil, fmt.Errorf("failed to get node: %w", err)
	}
	if node == nil {
		return nil, errors.New("node not found")
	}

	access, err := s.repo.GetSSHAccessByNodeID(ctx, nodeID)
	if err != nil {
		return nil, err
	}
	if access == nil {
		return nil, errors.New("ssh access is not configured for this node")
	}

	if access.Host == "" {
		return nil, errors.New("ssh host is not configured for this node")
	}
	if access.Username == "" {
		return nil, errors.New("ssh username is not configured for this node")
	}

	resolved := &sshAccessSecrets{access: access}

	switch strings.ToLower(strings.TrimSpace(access.AuthType)) {
	case "password":
		if access.PasswordEncrypted == "" {
			return nil, errors.New("ssh password is not configured for this node")
		}
		password, err := s.encryption.Decrypt(access.PasswordEncrypted)
		if err != nil {
			return nil, fmt.Errorf("failed to decrypt ssh password: %w", err)
		}
		resolved.password = password
	case "key":
		if access.PrivateKeyEncrypted == "" {
			return nil, errors.New("ssh private key is not configured for this node")
		}
		privateKey, err := s.encryption.Decrypt(access.PrivateKeyEncrypted)
		if err != nil {
			return nil, fmt.Errorf("failed to decrypt ssh private key: %w", err)
		}
		resolved.privateKey = privateKey

		if access.PassphraseEncrypted != "" {
			passphrase, err := s.encryption.Decrypt(access.PassphraseEncrypted)
			if err != nil {
				return nil, fmt.Errorf("failed to decrypt ssh passphrase: %w", err)
			}
			resolved.passphrase = passphrase
		}
	default:
		return nil, errors.New("ssh auth_type must be password or key")
	}

	return resolved, nil
}
