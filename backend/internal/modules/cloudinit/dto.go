package cloudinit

import "time"

type Image struct {
	ID              string    `json:"id"`
	Name            string    `json:"name"`
	OSType          string    `json:"os_type"`
	OSVersion       string    `json:"os_version,omitempty"`
	ConnectionID    string    `json:"connection_id"`
	ConnectionName  string    `json:"connection_name,omitempty"`
	NodeName        string    `json:"node_name"`
	SourceStorageID string    `json:"source_storage_id"`
	SourceVolumeID  string    `json:"source_volume_id"`
	DefaultUsername string    `json:"default_username"`
	ChecksumSHA256  string    `json:"checksum_sha256,omitempty"`
	Status          string    `json:"status"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type Template struct {
	ID              string    `json:"id"`
	Name            string    `json:"name"`
	ConnectionID    string    `json:"connection_id"`
	ConnectionName  string    `json:"connection_name,omitempty"`
	NodeID          string    `json:"node_id"`
	NodeName        string    `json:"node_name"`
	VMID            int       `json:"vmid"`
	SourceURL       string    `json:"source_url"`
	DownloadPath    string    `json:"download_path"`
	Checksum        string    `json:"checksum,omitempty"`
	TargetStorageID string    `json:"target_storage_id"`
	Bridge          string    `json:"bridge"`
	CPUCores        int       `json:"cpu_cores"`
	MemoryMB        int       `json:"memory_mb"`
	Status          string    `json:"status"`
	ProxmoxTaskUPID string    `json:"proxmox_task_upid,omitempty"`
	ErrorMessage    string    `json:"error_message,omitempty"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type CloudInitUser struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Username  string    `json:"username"`
	SSHKeys   []string  `json:"ssh_keys,omitempty"`
	IsDefault bool      `json:"is_default"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type CreateCloudInitUserRequest struct {
	Name      string   `json:"name"`
	Username  string   `json:"username"`
	SSHKeys   []string `json:"ssh_keys,omitempty"`
	IsDefault bool     `json:"is_default,omitempty"`
}

type CreateImageRequest struct {
	Name            string `json:"name"`
	OSType          string `json:"os_type"`
	OSVersion       string `json:"os_version,omitempty"`
	ConnectionID    string `json:"connection_id"`
	NodeName        string `json:"node_name"`
	SourceStorageID string `json:"source_storage_id"`
	SourceVolumeID  string `json:"source_volume_id"`
	DefaultUsername string `json:"default_username,omitempty"`
	ChecksumSHA256  string `json:"checksum_sha256,omitempty"`
}

type CreateTemplateRequest struct {
	Name         string `json:"name"`
	ConnectionID string `json:"connection_id"`
	NodeID       string `json:"node_id"`
	SourceURL    string `json:"source_url"`
	DownloadPath string `json:"download_path"`
	// Checksum is optional: "sha256:<hex>" or "sha512:<hex>". Verified by
	// the node agent (the SSH path ignores it).
	Checksum        string `json:"checksum,omitempty"`
	TargetStorageID string `json:"target_storage_id"`
	Bridge          string `json:"bridge,omitempty"`
	VMID            int    `json:"vmid,omitempty"`
	CPUCores        int    `json:"cpu_cores,omitempty"`
	MemoryMB        int    `json:"memory_mb,omitempty"`
}

type Deployment struct {
	ID               string   `json:"id"`
	ImageID          string   `json:"image_id"`
	ImageName        string   `json:"image_name,omitempty"`
	SourceStorageID  string   `json:"source_storage_id,omitempty"`
	SourceVolumeID   string   `json:"source_volume_id,omitempty"`
	Name             string   `json:"name"`
	VMID             int      `json:"vmid"`
	ConnectionID     string   `json:"connection_id"`
	ConnectionName   string   `json:"connection_name,omitempty"`
	NodeName         string   `json:"node_name"`
	TargetStorageID  string   `json:"target_storage_id"`
	Bridge           string   `json:"bridge"`
	ResourcePool     string   `json:"resource_pool,omitempty"`
	UserIDs          []string `json:"user_ids,omitempty"`
	UserNames        []string `json:"user_names,omitempty"`
	CPUCores         int      `json:"cpu_cores"`
	MemoryMB         int      `json:"memory_mb"`
	DiskGB           int      `json:"disk_gb"`
	Username         string   `json:"username"`
	SSHKeys          []string `json:"ssh_keys,omitempty"`
	PasswordSecretID string   `json:"password_secret_id,omitempty"`
	IPConfig         string   `json:"ip_config"`
	Status           string   `json:"status"`
	ProxmoxTaskUPID  string   `json:"proxmox_task_upid,omitempty"`
	ErrorMessage     string   `json:"error_message,omitempty"`
	// VMCreated is true once this deployment created the VM at (node, vmid).
	// Only loaded by GetDeployment.
	VMCreated bool      `json:"-"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type CreateDeploymentRequest struct {
	ImageID         string   `json:"image_id,omitempty"`
	SourceStorageID string   `json:"source_storage_id,omitempty"`
	SourceVolumeID  string   `json:"source_volume_id,omitempty"`
	Name            string   `json:"name"`
	VMID            int      `json:"vmid"`
	ConnectionID    string   `json:"connection_id"`
	NodeName        string   `json:"node_name"`
	TargetStorageID string   `json:"target_storage_id"`
	Bridge          string   `json:"bridge,omitempty"`
	ResourcePool    string   `json:"resource_pool,omitempty"`
	UserID          string   `json:"user_id,omitempty"`
	UserIDs         []string `json:"user_ids,omitempty"`
	CPUCores        int      `json:"cpu_cores"`
	MemoryMB        int      `json:"memory_mb"`
	DiskGB          int      `json:"disk_gb"`
	Username        string   `json:"username"`
	SSHKeys         []string `json:"ssh_keys,omitempty"`
	Password        string   `json:"password,omitempty"`
	IPConfig        string   `json:"ip_config,omitempty"`
}

type DeploymentActionResponse struct {
	JobID        string `json:"job_id"`
	DeploymentID string `json:"deployment_id"`
	Status       string `json:"status"`
}

type TemplateActionResponse struct {
	JobID      string `json:"job_id"`
	TemplateID string `json:"template_id"`
	VMID       int    `json:"vmid"`
	Status     string `json:"status"`
}

type Job struct {
	ID              string     `json:"id"`
	Type            string     `json:"type"`
	Status          string     `json:"status"`
	ResourceType    string     `json:"resource_type,omitempty"`
	ResourceID      string     `json:"resource_id,omitempty"`
	Progress        int        `json:"progress"`
	Message         string     `json:"message,omitempty"`
	ErrorMessage    string     `json:"error_message,omitempty"`
	ProxmoxTaskUPID string     `json:"proxmox_task_upid,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
	StartedAt       *time.Time `json:"started_at,omitempty"`
	CompletedAt     *time.Time `json:"completed_at,omitempty"`
	FailedAt        *time.Time `json:"failed_at,omitempty"`
}

type CreateJobRequest struct {
	Type         string `json:"type"`
	ResourceType string `json:"resource_type,omitempty"`
	ResourceID   string `json:"resource_id,omitempty"`
	Message      string `json:"message,omitempty"`
}

type JobResponse struct {
	Job Job `json:"job"`
}

type ResourcePool struct {
	PoolID  string `json:"pool_id"`
	Comment string `json:"comment,omitempty"`
}

type DeploymentUserSelection struct {
	UserID    string
	IsDefault bool
}

type DeploymentNetworkOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
	Type  string `json:"type"`
}
