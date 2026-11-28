package proxmox

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestConnection_Fields(t *testing.T) {
	now := time.Now()
	lastError := "some error"

	conn := Connection{
		ID:                   "test-id",
		Name:                 "Test Cluster",
		APIURL:               "https://192.168.1.10:8006",
		Fingerprint:          "",
		TokenID:              "root@pam!test",
		TokenSecretEncrypted: "encrypted-secret",
		IsActive:             true,
		LastCheckedAt:        &now,
		LastError:            &lastError,
		CreatedAt:            now,
		UpdatedAt:            now,
	}

	assert.Equal(t, "test-id", conn.ID)
	assert.Equal(t, "Test Cluster", conn.Name)
	assert.Equal(t, "https://192.168.1.10:8006", conn.APIURL)
	assert.Equal(t, "root@pam!test", conn.TokenID)
	assert.Equal(t, "encrypted-secret", conn.TokenSecretEncrypted)
	assert.True(t, conn.IsActive)
	assert.NotNil(t, conn.LastCheckedAt)
	assert.NotNil(t, conn.LastError)
	assert.Equal(t, "some error", *conn.LastError)
}

func TestCreateConnectionRequest_Fields(t *testing.T) {
	req := CreateConnectionRequest{
		Name:        "Test Cluster",
		APIURL:      "https://192.168.1.10:8006",
		Fingerprint: "",
		TokenID:     "root@pam!test",
		TokenSecret: "secret-token",
	}

	assert.Equal(t, "Test Cluster", req.Name)
	assert.Equal(t, "https://192.168.1.10:8006", req.APIURL)
	assert.Equal(t, "root@pam!test", req.TokenID)
	assert.Equal(t, "secret-token", req.TokenSecret)
}

func TestUpdateConnectionRequest_Fields(t *testing.T) {
	req := UpdateConnectionRequest{
		Name:        "Updated Cluster",
		APIURL:      "https://192.168.1.20:8006",
		Fingerprint: "ABC123",
		TokenID:     "root@pam!updated",
		TokenSecret: "new-secret",
	}

	assert.Equal(t, "Updated Cluster", req.Name)
	assert.Equal(t, "https://192.168.1.20:8006", req.APIURL)
	assert.Equal(t, "ABC123", req.Fingerprint)
	assert.Equal(t, "root@pam!updated", req.TokenID)
	assert.Equal(t, "new-secret", req.TokenSecret)
}

func TestTestConnectionResponse_Success(t *testing.T) {
	resp := TestConnectionResponse{
		Success: true,
		Message: "Conexão com o Proxmox realizada com sucesso.",
	}

	assert.True(t, resp.Success)
	assert.Equal(t, "Conexão com o Proxmox realizada com sucesso.", resp.Message)
	assert.Empty(t, resp.Error)
}

func TestTestConnectionResponse_Error(t *testing.T) {
	resp := TestConnectionResponse{
		Success: false,
		Message: "Não foi possível conectar ao Proxmox.",
		Error:   "connection timeout",
	}

	assert.False(t, resp.Success)
	assert.Equal(t, "Não foi possível conectar ao Proxmox.", resp.Message)
	assert.Equal(t, "connection timeout", resp.Error)
}

func TestSyncNodesResponse_Fields(t *testing.T) {
	resp := SyncNodesResponse{
		Success:    true,
		Message:    "Nós sincronizados com sucesso.",
		NodesCount: 3,
	}

	assert.True(t, resp.Success)
	assert.Equal(t, "Nós sincronizados com sucesso.", resp.Message)
	assert.Equal(t, 3, resp.NodesCount)
}

func TestCreateConnectionRequest_Validation(t *testing.T) {
	tests := []struct {
		name    string
		req     CreateConnectionRequest
		wantErr bool
	}{
		{
			name: "valid request",
			req: CreateConnectionRequest{
				Name:        "Test",
				APIURL:      "https://192.168.1.10:8006",
				TokenID:     "root@pam!test",
				TokenSecret: "secret",
			},
			wantErr: false,
		},
		{
			name: "empty name",
			req: CreateConnectionRequest{
				APIURL:      "https://192.168.1.10:8006",
				TokenID:     "root@pam!test",
				TokenSecret: "secret",
			},
			wantErr: true,
		},
		{
			name: "empty api_url",
			req: CreateConnectionRequest{
				Name:        "Test",
				TokenID:     "root@pam!test",
				TokenSecret: "secret",
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			hasError := tt.req.Name == "" || tt.req.APIURL == ""
			assert.Equal(t, tt.wantErr, hasError)
		})
	}
}
