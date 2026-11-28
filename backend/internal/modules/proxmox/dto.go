package proxmox

import "time"

type Connection struct {
	ID                   string     `json:"id"`
	Name                 string     `json:"name"`
	APIURL               string     `json:"api_url"`
	Fingerprint          string     `json:"fingerprint,omitempty"`
	TokenID              string     `json:"token_id"`
	TokenSecretEncrypted string     `json:"-"`
	IsActive             bool       `json:"is_active"`
	Latitude             *float64   `json:"latitude,omitempty"`
	Longitude            *float64   `json:"longitude,omitempty"`
	LocationName         string     `json:"location_name,omitempty"`
	LastCheckedAt        *time.Time `json:"last_checked_at,omitempty"`
	LastError            *string    `json:"last_error,omitempty"`
	CreatedAt            time.Time  `json:"created_at"`
	UpdatedAt            time.Time  `json:"updated_at"`
}

type CreateConnectionRequest struct {
	Name         string   `json:"name" validate:"required,min=1,max=120"`
	APIURL       string   `json:"api_url" validate:"required,url"`
	Fingerprint  string   `json:"fingerprint,omitempty"`
	TokenID      string   `json:"token_id" validate:"required"`
	TokenSecret  string   `json:"token_secret" validate:"required"`
	Latitude     *float64 `json:"latitude,omitempty"`
	Longitude    *float64 `json:"longitude,omitempty"`
	LocationName string   `json:"location_name,omitempty"`
}

type UpdateConnectionRequest struct {
	Name         string   `json:"name" validate:"required,min=1,max=120"`
	APIURL       string   `json:"api_url" validate:"required,url"`
	Fingerprint  string   `json:"fingerprint,omitempty"`
	TokenID      string   `json:"token_id" validate:"required"`
	TokenSecret  string   `json:"token_secret,omitempty"`
	Latitude     *float64 `json:"latitude,omitempty"`
	Longitude    *float64 `json:"longitude,omitempty"`
	LocationName string   `json:"location_name,omitempty"`
}

type TestConnectionResponse struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
	Error   string `json:"error,omitempty"`
}

type SyncNodesResponse struct {
	Success    bool   `json:"success"`
	Message    string `json:"message"`
	NodesCount int    `json:"nodes_count"`
}

type SyncExecution struct {
	ID             string     `json:"id"`
	ConnectionID   string     `json:"connection_id"`
	ConnectionName string     `json:"connection_name,omitempty"`
	Status         string     `json:"status"`
	StartedAt      time.Time  `json:"started_at"`
	FinishedAt     *time.Time `json:"finished_at,omitempty"`
	NodesSynced    int        `json:"nodes_synced"`
	ErrorMessage   string     `json:"error_message,omitempty"`
}

type SyncExecutionsResponse struct {
	Executions []SyncExecution `json:"executions"`
	Total      int             `json:"total"`
}

type NodeDetailsResponse struct {
	Node     NodeStatus               `json:"node"`
	Syslog   []string                 `json:"syslog,omitempty"`
	Updates  interface{}              `json:"updates,omitempty"`
	Firewall interface{}              `json:"firewall,omitempty"`
	Disks    []map[string]interface{} `json:"disks,omitempty"`
	Network  []map[string]interface{} `json:"network,omitempty"`
}

type ClusterConnectionSummary struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	APIURL       string `json:"api_url"`
	Fingerprint  string `json:"fingerprint,omitempty"`
	IsActive     bool   `json:"is_active"`
	LocationName string `json:"location_name,omitempty"`
}

type ClusterOverviewResponse struct {
	Connection   ClusterConnectionSummary `json:"connection"`
	GeneratedAt  time.Time                `json:"generated_at"`
	SuccessCount int                      `json:"success_count"`
	ErrorCount   int                      `json:"error_count"`
	Endpoints    []ClusterGETResult       `json:"endpoints"`
}

type ClusterCatalogResponse struct {
	Connection  ClusterConnectionSummary `json:"connection"`
	GeneratedAt time.Time                `json:"generated_at"`
	Endpoints   []ClusterGetEndpoint     `json:"endpoints"`
}

type ClusterEndpointResponse struct {
	Connection  ClusterConnectionSummary `json:"connection"`
	GeneratedAt time.Time                `json:"generated_at"`
	Endpoint    ClusterGETResult         `json:"endpoint"`
}
