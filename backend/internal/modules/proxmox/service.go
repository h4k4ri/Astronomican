package proxmox

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/h4k4ri/astronomican/backend/internal/shared/logger"
	"github.com/h4k4ri/astronomican/backend/internal/shared/security"
)

type Service struct {
	repo          *Repository
	encryption    *security.Encryption
	syncNodesFunc func(ctx context.Context, connID string) (any, error)
}

func NewService(repo *Repository, encryption *security.Encryption) *Service {
	return &Service{
		repo:       repo,
		encryption: encryption,
	}
}

func (s *Service) SetSyncNodesFunc(f func(ctx context.Context, connID string) (any, error)) {
	s.syncNodesFunc = f
}

func (s *Service) CreateConnection(ctx context.Context, req *CreateConnectionRequest) (*Connection, error) {
	if err := s.repo.ValidateURL(req.APIURL); err != nil {
		return nil, fmt.Errorf("invalid api_url: %w", err)
	}

	if err := s.testConnectionConfig(ctx, req.APIURL, req.TokenID, req.TokenSecret, req.Fingerprint); err != nil {
		return nil, fmt.Errorf("connection validation failed: %w", err)
	}

	encryptedSecret, err := s.encryption.Encrypt(req.TokenSecret)
	if err != nil {
		return nil, fmt.Errorf("failed to encrypt token secret: %w", err)
	}

	conn := &Connection{
		Name:                 req.Name,
		APIURL:               req.APIURL,
		Fingerprint:          req.Fingerprint,
		TokenID:              req.TokenID,
		TokenSecretEncrypted: encryptedSecret,
		IsActive:             true,
		Latitude:             req.Latitude,
		Longitude:            req.Longitude,
		LocationName:         req.LocationName,
	}

	if err := s.repo.Create(ctx, conn); err != nil {
		return nil, fmt.Errorf("failed to create connection: %w", err)
	}

	now := time.Now()
	conn.LastCheckedAt = &now
	conn.LastError = nil
	if err := s.repo.UpdateLastChecked(ctx, conn.ID, nil); err != nil {
		logger.Warn("failed to update last checked for new connection %s: %v", conn.ID, err)
	}

	return conn, nil
}

func (s *Service) GetConnection(ctx context.Context, id string) (*Connection, error) {
	conn, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get connection: %w", err)
	}
	if conn == nil {
		return nil, errors.New("connection not found")
	}
	return conn, nil
}

func (s *Service) GetAllConnections(ctx context.Context) ([]Connection, error) {
	return s.repo.GetAll(ctx)
}

func (s *Service) UpdateConnection(ctx context.Context, id string, req *UpdateConnectionRequest) (*Connection, error) {
	conn, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get connection: %w", err)
	}
	if conn == nil {
		return nil, errors.New("connection not found")
	}

	if err := s.repo.ValidateURL(req.APIURL); err != nil {
		return nil, fmt.Errorf("invalid api_url: %w", err)
	}

	conn.Name = req.Name
	conn.APIURL = req.APIURL
	conn.Fingerprint = req.Fingerprint
	conn.TokenID = req.TokenID
	conn.Latitude = req.Latitude
	conn.Longitude = req.Longitude
	conn.LocationName = req.LocationName

	if req.TokenSecret != "" {
		encryptedSecret, err := s.encryption.Encrypt(req.TokenSecret)
		if err != nil {
			return nil, fmt.Errorf("failed to encrypt token secret: %w", err)
		}
		conn.TokenSecretEncrypted = encryptedSecret
	}

	if err := s.repo.Update(ctx, conn); err != nil {
		return nil, fmt.Errorf("failed to update connection: %w", err)
	}

	return conn, nil
}

func (s *Service) DeleteConnection(ctx context.Context, id string) error {
	conn, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return fmt.Errorf("failed to get connection: %w", err)
	}
	if conn == nil {
		return errors.New("connection not found")
	}

	return s.repo.Delete(ctx, id)
}

func (s *Service) TestConnection(ctx context.Context, id string) (*TestConnectionResponse, error) {
	conn, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get connection: %w", err)
	}
	if conn == nil {
		return nil, errors.New("connection not found")
	}

	tokenSecret, err := s.encryption.Decrypt(conn.TokenSecretEncrypted)
	if err != nil {
		return &TestConnectionResponse{
			Success: false,
			Message: "Failed to decrypt token secret",
			Error:   err.Error(),
		}, nil
	}

	if err := s.testConnectionConfig(ctx, conn.APIURL, conn.TokenID, tokenSecret, conn.Fingerprint); err != nil {
		lastError := err.Error()
		_ = s.repo.UpdateLastChecked(ctx, id, &lastError)
		return &TestConnectionResponse{
			Success: false,
			Message: "Failed to create Proxmox client",
			Error:   err.Error(),
		}, nil
	}

	now := time.Now()
	conn.LastCheckedAt = &now
	s.repo.UpdateLastChecked(ctx, id, nil)

	return &TestConnectionResponse{
		Success: true,
		Message: "Conexão com o Proxmox realizada com sucesso.",
	}, nil
}

func (s *Service) SyncNodes(ctx context.Context, connID string) (*SyncNodesResponse, error) {
	conn, err := s.repo.GetByID(ctx, connID)
	if err != nil {
		return nil, fmt.Errorf("failed to get connection: %w", err)
	}
	if conn == nil {
		return nil, errors.New("connection not found")
	}

	exec := &SyncExecution{
		ConnectionID: connID,
		Status:       "running",
		StartedAt:    time.Now(),
	}

	if err := s.repo.CreateSyncExecution(ctx, exec); err != nil {
		return nil, fmt.Errorf("failed to create sync execution record: %w", err)
	}

	tokenSecret, err := s.encryption.Decrypt(conn.TokenSecretEncrypted)
	if err != nil {
		exec.Status = "failed"
		exec.ErrorMessage = "failed to decrypt token secret"
		finishedAt := time.Now()
		exec.FinishedAt = &finishedAt
		s.repo.UpdateSyncExecution(ctx, exec)
		return nil, fmt.Errorf("failed to decrypt token secret: %w", err)
	}

	client, err := s.newProxmoxClientForCredentials(conn.APIURL, conn.TokenID, tokenSecret, conn.Fingerprint)
	if err != nil {
		exec.Status = "failed"
		exec.ErrorMessage = "failed to create proxmox client"
		finishedAt := time.Now()
		exec.FinishedAt = &finishedAt
		s.repo.UpdateSyncExecution(ctx, exec)
		return nil, fmt.Errorf("failed to create proxmox client: %w", err)
	}

	nodes, err := client.GetNodes(ctx)
	if err != nil {
		exec.Status = "failed"
		exec.ErrorMessage = err.Error()
		finishedAt := time.Now()
		exec.FinishedAt = &finishedAt
		s.repo.UpdateSyncExecution(ctx, exec)
		return nil, fmt.Errorf("failed to get nodes from proxmox: %w", err)
	}

	if s.syncNodesFunc != nil {
		_, err = s.syncNodesFunc(ctx, connID)
		if err != nil {
			logger.Warn("failed to sync nodes to database: %v", err)
		}
	}

	exec.Status = "success"
	exec.NodesSynced = len(nodes)
	finishedAt := time.Now()
	exec.FinishedAt = &finishedAt
	s.repo.UpdateSyncExecution(ctx, exec)

	return &SyncNodesResponse{
		Success:    true,
		Message:    fmt.Sprintf("Encontrados %d nós no cluster", len(nodes)),
		NodesCount: len(nodes),
	}, nil
}

func (s *Service) GetSyncExecutions(ctx context.Context, limit, offset int) ([]SyncExecution, int, error) {
	return s.repo.GetSyncExecutions(ctx, limit, offset)
}

func (s *Service) GetDecryptedTokenSecret(conn *Connection) (string, error) {
	return s.encryption.Decrypt(conn.TokenSecretEncrypted)
}

func (s *Service) testConnectionConfig(ctx context.Context, apiURL, tokenID, tokenSecret, fingerprint string) error {
	client, err := s.newProxmoxClientForCredentials(apiURL, tokenID, tokenSecret, fingerprint)
	if err != nil {
		return fmt.Errorf("failed to create proxmox client: %w", err)
	}

	if err := client.TestConnection(ctx); err != nil {
		return err
	}

	return nil
}

func (s *Service) newProxmoxClientForCredentials(apiURL, tokenID, tokenSecret, fingerprint string) (*ProxmoxClient, error) {
	// Validation on save should fail fast if the Proxmox endpoint is unreachable.
	client, err := NewProxmoxClient(apiURL, tokenID, tokenSecret, fingerprint, 15)
	if err != nil {
		return nil, err
	}

	return client, nil
}

func (s *Service) GetClusterOverview(ctx context.Context, id string) (*ClusterOverviewResponse, error) {
	conn, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get connection: %w", err)
	}
	if conn == nil {
		return nil, errors.New("connection not found")
	}

	tokenSecret, err := s.encryption.Decrypt(conn.TokenSecretEncrypted)
	if err != nil {
		return nil, fmt.Errorf("failed to decrypt token secret: %w", err)
	}

	client, err := NewProxmoxClient(
		conn.APIURL,
		conn.TokenID,
		tokenSecret,
		conn.Fingerprint,
		60,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create proxmox client: %w", err)
	}

	endpoints := CollectClusterGETs(ctx, client.Client, ClusterAllGETs)

	successCount := 0
	errorCount := 0
	for _, endpoint := range endpoints {
		if endpoint.Error != "" {
			errorCount++
			continue
		}
		successCount++
	}

	return &ClusterOverviewResponse{
		Connection: ClusterConnectionSummary{
			ID:           conn.ID,
			Name:         conn.Name,
			APIURL:       conn.APIURL,
			Fingerprint:  conn.Fingerprint,
			IsActive:     conn.IsActive,
			LocationName: conn.LocationName,
		},
		GeneratedAt:  time.Now(),
		SuccessCount: successCount,
		ErrorCount:   errorCount,
		Endpoints:    endpoints,
	}, nil
}

func (s *Service) GetClusterCatalog(ctx context.Context, id string) (*ClusterCatalogResponse, error) {
	conn, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get connection: %w", err)
	}
	if conn == nil {
		return nil, errors.New("connection not found")
	}

	return &ClusterCatalogResponse{
		Connection:  clusterConnectionSummary(conn),
		GeneratedAt: time.Now(),
		Endpoints:   ClusterCatalog(),
	}, nil
}

func (s *Service) GetClusterEndpoint(ctx context.Context, id, endpointName string) (*ClusterEndpointResponse, error) {
	conn, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, fmt.Errorf("failed to get connection: %w", err)
	}
	if conn == nil {
		return nil, errors.New("connection not found")
	}

	endpoint, ok := findClusterEndpoint(endpointName)
	if !ok {
		return nil, errors.New("cluster endpoint not found")
	}

	tokenSecret, err := s.encryption.Decrypt(conn.TokenSecretEncrypted)
	if err != nil {
		return nil, fmt.Errorf("failed to decrypt token secret: %w", err)
	}

	client, err := NewProxmoxClient(
		conn.APIURL,
		conn.TokenID,
		tokenSecret,
		conn.Fingerprint,
		60,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to create proxmox client: %w", err)
	}

	result := CollectClusterGETs(ctx, client.Client, []ClusterGetEndpoint{endpoint})[0]
	result.Data = normalizeClusterEndpointData(endpointName, result.Data)

	return &ClusterEndpointResponse{
		Connection:  clusterConnectionSummary(conn),
		GeneratedAt: time.Now(),
		Endpoint:    result,
	}, nil
}

func normalizeClusterEndpointData(endpointName string, raw any) any {
	switch endpointName {
	case "sdn_vnets", "cluster_resources_sdn":
		return normalizeSdnVnetNames(raw)
	default:
		return raw
	}
}

func normalizeSdnVnetNames(raw any) []string {
	items := extractClusterItems(raw)
	if len(items) == 0 {
		return nil
	}

	seen := make(map[string]struct{}, len(items))
	names := make([]string, 0, len(items))

	for _, item := range items {
		name := firstClusterString(item, "vnet", "name", "alias", "id", "iface")
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		if idx := strings.Index(name, "/"); idx >= 0 {
			name = strings.TrimSpace(name[idx+1:])
		}
		if name == "" {
			continue
		}
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		names = append(names, name)
	}

	return names
}

func clusterConnectionSummary(conn *Connection) ClusterConnectionSummary {
	return ClusterConnectionSummary{
		ID:           conn.ID,
		Name:         conn.Name,
		APIURL:       conn.APIURL,
		Fingerprint:  conn.Fingerprint,
		IsActive:     conn.IsActive,
		LocationName: conn.LocationName,
	}
}

func findClusterEndpoint(name string) (ClusterGetEndpoint, bool) {
	for _, endpoint := range ClusterCatalog() {
		if endpoint.Name == name {
			return endpoint, true
		}
	}
	return ClusterGetEndpoint{}, false
}
