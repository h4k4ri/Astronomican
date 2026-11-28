package cloudinit

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/h4k4ri/astronomican/backend/internal/modules/nodes"
	"github.com/h4k4ri/astronomican/backend/internal/modules/proxmox"
	"github.com/h4k4ri/astronomican/backend/internal/shared/logger"
	"github.com/h4k4ri/astronomican/backend/internal/shared/security"
)

type Service struct {
	repo           *Repository
	nodesRepo      *nodes.Repository
	proxmoxRepo    *proxmox.Repository
	proxmoxService *proxmox.Service
	encryption     *security.Encryption
	// agents is optional: when set, nodes with an online agent run jobs there.
	agents AgentRunner

	// inFlight holds the ids of deployments with a job currently running, so
	// two jobs never act on the same VM at once.
	opMu     sync.Mutex
	inFlight map[string]struct{}
}

var (
	// ErrDeploymentBusy is returned when a deployment already has a job running.
	ErrDeploymentBusy = errors.New("another operation is already running for this deployment")
	// ErrVMIDReserved is returned when a live deployment already uses the VMID.
	ErrVMIDReserved = errors.New("vmid is already used by another deployment")
	// ErrNoVM is returned when an action needs a VM this deployment never created.
	ErrNoVM = errors.New("this deployment has no virtual machine: it failed before creating one")
)

// beginOperation reserves the deployment for one job.
func (s *Service) beginOperation(deploymentID string) error {
	s.opMu.Lock()
	defer s.opMu.Unlock()
	if _, busy := s.inFlight[deploymentID]; busy {
		return ErrDeploymentBusy
	}
	s.inFlight[deploymentID] = struct{}{}
	return nil
}

func (s *Service) endOperation(deploymentID string) {
	s.opMu.Lock()
	defer s.opMu.Unlock()
	delete(s.inFlight, deploymentID)
}

// runJob runs a reserved deployment job in the background and always releases
// the reservation, even if the job panics.
func (s *Service) runJob(deploymentID, jobID string, run func(ctx context.Context)) {
	go func() {
		defer s.endOperation(deploymentID)
		defer func() {
			if recovered := recover(); recovered != nil {
				logger.Warn("cloudinit job %s panicked: %v", jobID, recovered)
				ctx := context.Background()
				if job, err := s.repo.GetJob(ctx, jobID); err == nil && job != nil {
					_ = s.setJobFailed(ctx, job, "Job crashed", fmt.Errorf("internal error: %v", recovered))
				}
				s.setDeploymentState(ctx, deploymentID, "error", "", "internal error while running the job")
			}
		}()
		run(context.Background())
	}()
}

// RecoverInterrupted closes work left "in progress" by a previous process.
// Call it once at startup, before serving requests.
func (s *Service) RecoverInterrupted(ctx context.Context) error {
	jobs, deployments, templates, err := s.repo.FailInterruptedWork(ctx)
	if err != nil {
		return err
	}
	if jobs+deployments+templates > 0 {
		logger.Warn("cloudinit: closed work interrupted by a restart (jobs=%d deployments=%d templates=%d)", jobs, deployments, templates)
	}
	return nil
}

func NewService(repo *Repository, nodesRepo *nodes.Repository, proxmoxRepo *proxmox.Repository, proxmoxService *proxmox.Service, encryption *security.Encryption) *Service {
	return &Service{
		repo:           repo,
		nodesRepo:      nodesRepo,
		proxmoxRepo:    proxmoxRepo,
		proxmoxService: proxmoxService,
		encryption:     encryption,
		inFlight:       make(map[string]struct{}),
	}
}

func (s *Service) ListImages(ctx context.Context) ([]Image, error) {
	return s.repo.ListImages(ctx)
}

func (s *Service) CreateImage(ctx context.Context, req *CreateImageRequest) (*Image, error) {
	if err := validateCreateImageRequest(req); err != nil {
		return nil, err
	}

	image := &Image{
		Name:            strings.TrimSpace(req.Name),
		OSType:          strings.TrimSpace(req.OSType),
		OSVersion:       strings.TrimSpace(req.OSVersion),
		ConnectionID:    strings.TrimSpace(req.ConnectionID),
		NodeName:        strings.TrimSpace(req.NodeName),
		SourceStorageID: strings.TrimSpace(req.SourceStorageID),
		SourceVolumeID:  strings.TrimSpace(req.SourceVolumeID),
		DefaultUsername: defaultString(strings.TrimSpace(req.DefaultUsername), "ubuntu"),
		ChecksumSHA256:  strings.TrimSpace(req.ChecksumSHA256),
	}

	if err := s.repo.CreateImage(ctx, image); err != nil {
		return nil, err
	}

	return image, nil
}

func (s *Service) GetImage(ctx context.Context, id string) (*Image, error) {
	image, err := s.repo.GetImage(ctx, id)
	if err != nil {
		return nil, err
	}
	if image == nil {
		return nil, errors.New("image not found")
	}
	return image, nil
}

func (s *Service) DeleteImage(ctx context.Context, id string) error {
	return s.repo.DeleteImage(ctx, id)
}

func (s *Service) ListUsers(ctx context.Context) ([]CloudInitUser, error) {
	return s.repo.ListUsers(ctx)
}

func (s *Service) GetUser(ctx context.Context, id string) (*CloudInitUser, error) {
	user, err := s.repo.GetUser(ctx, id)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, errors.New("user not found")
	}
	return user, nil
}

func (s *Service) CreateUser(ctx context.Context, req *CreateCloudInitUserRequest) (*CloudInitUser, error) {
	if err := validateCreateCloudInitUserRequest(req); err != nil {
		return nil, err
	}

	user := &CloudInitUser{
		Name:      strings.TrimSpace(req.Name),
		Username:  strings.TrimSpace(req.Username),
		SSHKeys:   normalizeSSHKeys(req.SSHKeys),
		IsDefault: req.IsDefault,
	}

	if err := s.repo.CreateUser(ctx, user); err != nil {
		return nil, err
	}

	return user, nil
}

func (s *Service) DeleteUser(ctx context.Context, id string) error {
	return s.repo.DeleteUser(ctx, id)
}

func (s *Service) ListDeploymentNetworkOptions(ctx context.Context, nodeID string) ([]DeploymentNetworkOption, error) {
	if strings.TrimSpace(nodeID) == "" {
		return nil, errors.New("node_id is required")
	}

	if s.nodesRepo == nil {
		return nil, fmt.Errorf("nodes repository is not configured")
	}

	node, err := s.nodesRepo.GetByID(ctx, nodeID)
	if err != nil {
		return nil, fmt.Errorf("failed to get node: %w", err)
	}
	if node == nil {
		return nil, errors.New("node not found")
	}

	bundle, err := s.newProxmoxClient(ctx, node.ProxmoxConnectionID)
	if err != nil {
		return nil, err
	}

	bridges, err := bundle.client.GetNodeNetwork(ctx, node.NodeName)
	if err != nil {
		return nil, fmt.Errorf("failed to get node network: %w", err)
	}

	options := buildDeploymentNetworkOptions(bridges)

	if rawVnets, err := bundle.client.GetRaw(ctx, "/cluster/sdn/vnets"); err == nil {
		options = mergeDeploymentNetworkOptions(options, buildSdnDeploymentNetworkOptions(rawVnets)...)
	}
	if rawSDNResources, err := bundle.client.GetRawWithParams(ctx, "/cluster/resources", map[string]any{"type": "sdn"}); err == nil {
		options = mergeDeploymentNetworkOptions(options, buildSdnDeploymentNetworkOptions(rawSDNResources)...)
	}

	return options, nil
}

func (s *Service) ListDeployments(ctx context.Context) ([]Deployment, error) {
	return s.repo.ListDeployments(ctx)
}

func (s *Service) GetDeployment(ctx context.Context, id string) (*Deployment, error) {
	deployment, err := s.repo.GetDeployment(ctx, id)
	if err != nil {
		return nil, err
	}
	if deployment == nil {
		return nil, errors.New("deployment not found")
	}
	return deployment, nil
}

func (s *Service) CreateDeployment(ctx context.Context, req *CreateDeploymentRequest) (*DeploymentActionResponse, error) {
	if err := validateCreateDeploymentRequest(req); err != nil {
		return nil, err
	}

	var image *Image
	var err error
	if strings.TrimSpace(req.ImageID) != "" {
		image, err = s.repo.GetImage(ctx, req.ImageID)
		if err != nil {
			return nil, err
		}
		if image == nil {
			return nil, errors.New("image not found")
		}
	}

	sourceStorageID := strings.TrimSpace(req.SourceStorageID)
	sourceVolumeID := strings.TrimSpace(req.SourceVolumeID)
	if sourceStorageID == "" && image != nil {
		sourceStorageID = image.SourceStorageID
	}
	if sourceVolumeID == "" && image != nil {
		sourceVolumeID = image.SourceVolumeID
	}
	if sourceStorageID == "" || sourceVolumeID == "" {
		return nil, errors.New("source_storage_id and source_volume_id are required")
	}

	deployment := &Deployment{
		ImageID:         defaultString(strings.TrimSpace(req.ImageID), ""),
		SourceStorageID: sourceStorageID,
		SourceVolumeID:  sourceVolumeID,
		Name:            strings.TrimSpace(req.Name),
		VMID:            req.VMID,
		ConnectionID:    strings.TrimSpace(req.ConnectionID),
		NodeName:        strings.TrimSpace(req.NodeName),
		TargetStorageID: strings.TrimSpace(req.TargetStorageID),
		Bridge:          defaultString(strings.TrimSpace(req.Bridge), "vmbr0"),
		ResourcePool:    strings.TrimSpace(req.ResourcePool),
		CPUCores:        req.CPUCores,
		MemoryMB:        req.MemoryMB,
		DiskGB:          req.DiskGB,
		IPConfig:        defaultString(strings.TrimSpace(req.IPConfig), "ip=dhcp"),
		Status:          "pending",
	}

	selectedUserIDs := normalizeSelectionIDs(req.UserIDs, req.UserID)
	users, err := s.repo.ListUsers(ctx)
	if err != nil {
		return nil, err
	}

	userIndex := make(map[string]CloudInitUser, len(users))
	defaultUsers := make([]CloudInitUser, 0)
	selectedUsers := make([]CloudInitUser, 0, len(selectedUserIDs))
	for _, user := range users {
		userIndex[user.ID] = user
		if user.IsDefault && user.Status == "active" {
			defaultUsers = append(defaultUsers, user)
		}
	}

	seen := map[string]struct{}{}
	for _, userID := range selectedUserIDs {
		user, ok := userIndex[userID]
		if !ok {
			return nil, errors.New("user not found")
		}
		if user.Status != "active" {
			return nil, errors.New("user is not active")
		}
		if _, exists := seen[user.ID]; exists {
			continue
		}
		seen[user.ID] = struct{}{}
		selectedUsers = append(selectedUsers, user)
	}

	selectedUsername := strings.TrimSpace(req.Username)
	if selectedUsername == "" {
		switch {
		case len(selectedUsers) == 1:
			selectedUsername = selectedUsers[0].Username
		case len(defaultUsers) == 1 && len(selectedUsers) == 0:
			selectedUsername = defaultUsers[0].Username
		case image != nil:
			selectedUsername = strings.TrimSpace(image.DefaultUsername)
		}
	}
	if selectedUsername == "" {
		return nil, errors.New("username is required")
	}
	deployment.Username = selectedUsername

	selectionMap := map[string]DeploymentUserSelection{}
	selectionOrder := make([]DeploymentUserSelection, 0, len(defaultUsers)+len(selectedUsers))
	addSelection := func(user CloudInitUser, isDefault bool) {
		if _, exists := selectionMap[user.ID]; exists {
			if isDefault {
				current := selectionMap[user.ID]
				current.IsDefault = true
				selectionMap[user.ID] = current
			}
			return
		}
		selection := DeploymentUserSelection{UserID: user.ID, IsDefault: isDefault}
		selectionMap[user.ID] = selection
		selectionOrder = append(selectionOrder, selection)
	}

	for _, user := range defaultUsers {
		addSelection(user, true)
		deployment.SSHKeys = mergeSSHKeys(deployment.SSHKeys, user.SSHKeys)
	}
	for _, user := range selectedUsers {
		addSelection(user, false)
		deployment.SSHKeys = mergeSSHKeys(deployment.SSHKeys, user.SSHKeys)
	}
	deployment.SSHKeys = mergeSSHKeys(deployment.SSHKeys, req.SSHKeys)

	if err := s.repo.CreateDeployment(ctx, deployment, selectionOrder); err != nil {
		return nil, err
	}

	job := &Job{
		Type:         "cloudinit.deploy",
		Status:       "pending",
		ResourceType: "cloudinit_deployment",
		ResourceID:   deployment.ID,
		Message:      "Deployment queued",
		Progress:     0,
	}
	if err := s.beginOperation(deployment.ID); err != nil {
		return nil, err
	}
	if err := s.repo.CreateJob(ctx, job); err != nil {
		s.endOperation(deployment.ID)
		return nil, err
	}

	password := req.Password
	s.runJob(deployment.ID, job.ID, func(jobCtx context.Context) {
		s.runDeploymentJob(jobCtx, deployment.ID, job.ID, password)
	})

	return &DeploymentActionResponse{
		JobID:        job.ID,
		DeploymentID: deployment.ID,
		Status:       deployment.Status,
	}, nil
}

func (s *Service) StartDeployment(ctx context.Context, id string) (*DeploymentActionResponse, error) {
	deployment, err := s.GetDeployment(ctx, id)
	if err != nil {
		return nil, err
	}
	if deployment.Status == "deleted" {
		return nil, errors.New("deployment already deleted")
	}
	if !deployment.VMCreated {
		return nil, ErrNoVM
	}

	job := &Job{
		Type:         "cloudinit.start",
		Status:       "pending",
		ResourceType: "cloudinit_deployment",
		ResourceID:   deployment.ID,
		Message:      "Start queued",
		Progress:     0,
	}
	if err := s.beginOperation(deployment.ID); err != nil {
		return nil, err
	}
	if err := s.repo.CreateJob(ctx, job); err != nil {
		s.endOperation(deployment.ID)
		return nil, err
	}

	s.runJob(deployment.ID, job.ID, func(jobCtx context.Context) {
		s.runStartStopDeleteJob(jobCtx, deployment.ID, job.ID, "running")
	})

	return &DeploymentActionResponse{
		JobID:        job.ID,
		DeploymentID: deployment.ID,
		Status:       "starting",
	}, nil
}

func (s *Service) StopDeployment(ctx context.Context, id string) (*DeploymentActionResponse, error) {
	deployment, err := s.GetDeployment(ctx, id)
	if err != nil {
		return nil, err
	}
	if deployment.Status == "deleted" {
		return nil, errors.New("deployment already deleted")
	}
	if !deployment.VMCreated {
		return nil, ErrNoVM
	}

	job := &Job{
		Type:         "cloudinit.stop",
		Status:       "pending",
		ResourceType: "cloudinit_deployment",
		ResourceID:   deployment.ID,
		Message:      "Stop queued",
		Progress:     0,
	}
	if err := s.beginOperation(deployment.ID); err != nil {
		return nil, err
	}
	if err := s.repo.CreateJob(ctx, job); err != nil {
		s.endOperation(deployment.ID)
		return nil, err
	}

	s.runJob(deployment.ID, job.ID, func(jobCtx context.Context) {
		s.runStartStopDeleteJob(jobCtx, deployment.ID, job.ID, "stopped")
	})

	return &DeploymentActionResponse{
		JobID:        job.ID,
		DeploymentID: deployment.ID,
		Status:       "stopping",
	}, nil
}

func (s *Service) DeleteDeployment(ctx context.Context, id string) (*DeploymentActionResponse, error) {
	deployment, err := s.GetDeployment(ctx, id)
	if err != nil {
		return nil, err
	}
	if deployment.Status == "deleted" {
		return nil, errors.New("deployment already deleted")
	}

	job := &Job{
		Type:         "cloudinit.delete",
		Status:       "pending",
		ResourceType: "cloudinit_deployment",
		ResourceID:   deployment.ID,
		Message:      "Delete queued",
		Progress:     0,
	}
	if err := s.beginOperation(deployment.ID); err != nil {
		return nil, err
	}
	if err := s.repo.CreateJob(ctx, job); err != nil {
		s.endOperation(deployment.ID)
		return nil, err
	}

	s.runJob(deployment.ID, job.ID, func(jobCtx context.Context) {
		s.runStartStopDeleteJob(jobCtx, deployment.ID, job.ID, "deleted")
	})

	return &DeploymentActionResponse{
		JobID:        job.ID,
		DeploymentID: deployment.ID,
		Status:       "deleting",
	}, nil
}

func (s *Service) GetJob(ctx context.Context, id string) (*Job, error) {
	job, err := s.repo.GetJob(ctx, id)
	if err != nil {
		return nil, err
	}
	if job == nil {
		return nil, errors.New("job not found")
	}
	return job, nil
}

func (s *Service) ListJobs(ctx context.Context, limit int) ([]Job, error) {
	return s.repo.ListJobs(ctx, limit)
}

func (s *Service) ListResourcePools(ctx context.Context, connectionID string) ([]ResourcePool, error) {
	if strings.TrimSpace(connectionID) == "" {
		return []ResourcePool{}, errors.New("connection_id is required")
	}

	bundle, err := s.newProxmoxClient(ctx, connectionID)
	if err != nil {
		return nil, err
	}

	pools, err := bundle.client.Client.Pools(ctx)
	if err != nil {
		return nil, err
	}

	result := make([]ResourcePool, 0, len(pools))
	for _, pool := range pools {
		result = append(result, ResourcePool{
			PoolID:  pool.PoolID,
			Comment: pool.Comment,
		})
	}

	return result, nil
}

func validateCreateImageRequest(req *CreateImageRequest) error {
	if req == nil {
		return errors.New("request is required")
	}
	if strings.TrimSpace(req.Name) == "" {
		return errors.New("name is required")
	}
	if strings.TrimSpace(req.OSType) == "" {
		return errors.New("os_type is required")
	}
	if strings.TrimSpace(req.ConnectionID) == "" {
		return errors.New("connection_id is required")
	}
	if strings.TrimSpace(req.NodeName) == "" {
		return errors.New("node_name is required")
	}
	if strings.TrimSpace(req.SourceStorageID) == "" {
		return errors.New("source_storage_id is required")
	}
	if strings.TrimSpace(req.SourceVolumeID) == "" {
		return errors.New("source_volume_id is required")
	}
	return nil
}

func validateCreateCloudInitUserRequest(req *CreateCloudInitUserRequest) error {
	if req == nil {
		return errors.New("request is required")
	}
	if strings.TrimSpace(req.Name) == "" {
		return errors.New("name is required")
	}
	if strings.TrimSpace(req.Username) == "" {
		return errors.New("username is required")
	}
	return nil
}

func validateCreateDeploymentRequest(req *CreateDeploymentRequest) error {
	if req == nil {
		return errors.New("request is required")
	}
	if strings.TrimSpace(req.Name) == "" {
		return errors.New("name is required")
	}
	if req.VMID <= 0 {
		return errors.New("vmid is required")
	}
	if strings.TrimSpace(req.ConnectionID) == "" {
		return errors.New("connection_id is required")
	}
	if strings.TrimSpace(req.NodeName) == "" {
		return errors.New("node_name is required")
	}
	if strings.TrimSpace(req.TargetStorageID) == "" {
		return errors.New("target_storage_id is required")
	}
	if strings.TrimSpace(req.ImageID) == "" {
		if strings.TrimSpace(req.SourceStorageID) == "" {
			return errors.New("source_storage_id is required")
		}
		if strings.TrimSpace(req.SourceVolumeID) == "" {
			return errors.New("source_volume_id is required")
		}
	}
	if bridge := strings.TrimSpace(req.Bridge); bridge != "" && strings.Contains(bridge, ",") {
		return errors.New("bridge is invalid")
	}
	if pool := strings.TrimSpace(req.ResourcePool); pool != "" && strings.Contains(pool, ",") {
		return errors.New("resource_pool is invalid")
	}
	if req.CPUCores < 1 {
		return errors.New("cpu_cores must be greater than or equal to 1")
	}
	if req.MemoryMB < 512 {
		return errors.New("memory_mb must be greater than or equal to 512")
	}
	if req.DiskGB < 1 {
		return errors.New("disk_gb must be greater than or equal to 1")
	}
	return nil
}

func defaultString(value, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

func normalizeSSHKeys(keys []string) []string {
	result := make([]string, 0, len(keys))
	for _, key := range keys {
		trimmed := strings.TrimSpace(key)
		if trimmed != "" {
			result = append(result, trimmed)
		}
	}
	return result
}

func mergeSSHKeys(base, extra []string) []string {
	seen := map[string]struct{}{}
	result := make([]string, 0, len(base)+len(extra))

	appendUnique := func(keys []string) {
		for _, key := range keys {
			trimmed := strings.TrimSpace(key)
			if trimmed == "" {
				continue
			}
			if _, ok := seen[trimmed]; ok {
				continue
			}
			seen[trimmed] = struct{}{}
			result = append(result, trimmed)
		}
	}

	appendUnique(base)
	appendUnique(extra)
	return result
}

func normalizeSelectionIDs(ids []string, single string) []string {
	seen := map[string]struct{}{}
	result := make([]string, 0, len(ids)+1)

	appendID := func(id string) {
		trimmed := strings.TrimSpace(id)
		if trimmed == "" {
			return
		}
		if _, exists := seen[trimmed]; exists {
			return
		}
		seen[trimmed] = struct{}{}
		result = append(result, trimmed)
	}

	for _, id := range ids {
		appendID(id)
	}
	appendID(single)

	return result
}

func (s *Service) setJobRunning(ctx context.Context, job *Job, message string, progress int) error {
	now := time.Now()
	job.Status = "running"
	job.Message = message
	job.Progress = progress
	job.StartedAt = &now
	return s.repo.UpdateJob(ctx, job)
}

func (s *Service) setJobCompleted(ctx context.Context, job *Job, message string, progress int) error {
	now := time.Now()
	job.Status = "completed"
	job.Message = message
	job.Progress = progress
	job.CompletedAt = &now
	return s.repo.UpdateJob(ctx, job)
}

func (s *Service) setJobFailed(ctx context.Context, job *Job, message string, err error) error {
	now := time.Now()
	job.Status = "failed"
	job.Message = message
	job.ErrorMessage = err.Error()
	job.FailedAt = &now
	job.Progress = 100
	return s.repo.UpdateJob(ctx, job)
}

func (s *Service) setDeploymentState(ctx context.Context, deploymentID, status string, upid string, errMessage string) {
	if err := s.repo.UpdateDeploymentStatus(ctx, deploymentID, status, upid, errMessage); err != nil {
		logger.Warn("failed to update deployment %s status: %v", deploymentID, err)
	}
}

func isNotFoundError(err error) bool {
	if err == nil {
		return false
	}

	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "not found") ||
		strings.Contains(msg, "404") ||
		strings.Contains(msg, "does not exist") ||
		strings.Contains(msg, "not exist") ||
		(strings.Contains(msg, "config") && strings.Contains(msg, "exist"))
}

func buildDeploymentNetworkOptions(networks []map[string]any) []DeploymentNetworkOption {
	options := make([]DeploymentNetworkOption, 0, len(networks))
	seen := map[string]struct{}{}

	add := func(value, label, typ string) {
		normalized := strings.TrimSpace(value)
		if normalized == "" {
			return
		}
		if _, exists := seen[normalized]; exists {
			return
		}
		seen[normalized] = struct{}{}
		options = append(options, DeploymentNetworkOption{
			Value: normalized,
			Label: strings.TrimSpace(label),
			Type:  typ,
		})
	}

	for _, network := range networks {
		if strings.ToLower(strings.TrimSpace(firstMapString(network, "type"))) != "bridge" {
			continue
		}

		iface := strings.TrimSpace(firstMapString(network, "iface", "name", "id"))
		if iface == "" {
			continue
		}

		label := iface
		parts := make([]string, 0, 2)
		if comment := strings.TrimSpace(firstMapString(network, "comments", "comment")); comment != "" {
			parts = append(parts, comment)
		}
		if ports := strings.TrimSpace(firstMapString(network, "bridge_ports")); ports != "" {
			parts = append(parts, "ports: "+ports)
		}
		if len(parts) > 0 {
			label = iface + " - " + strings.Join(parts, " · ")
		}

		add(iface, label, "bridge")
	}

	return options
}

func buildSdnDeploymentNetworkOptions(raw any) []DeploymentNetworkOption {
	items := extractAnyMapItems(raw)
	if len(items) == 0 {
		return nil
	}

	options := make([]DeploymentNetworkOption, 0, len(items))
	seen := map[string]struct{}{}

	add := func(value, label string) {
		normalized := strings.TrimSpace(value)
		if normalized == "" {
			return
		}
		if _, exists := seen[normalized]; exists {
			return
		}
		seen[normalized] = struct{}{}
		options = append(options, DeploymentNetworkOption{
			Value: normalized,
			Label: strings.TrimSpace(label),
			Type:  "vnet",
		})
	}

	for _, item := range items {
		name := strings.TrimSpace(firstMapString(item, "vnet", "name", "alias", "id", "iface"))
		if name == "" {
			continue
		}
		if idx := strings.Index(name, "/"); idx >= 0 {
			name = strings.TrimSpace(name[idx+1:])
		}
		if name == "" {
			continue
		}

		alias := strings.TrimSpace(firstMapString(item, "alias", "description", "comment"))
		zone := strings.TrimSpace(firstMapString(item, "zone", "zone_name"))
		label := name
		parts := make([]string, 0, 2)
		if alias != "" && alias != name {
			parts = append(parts, alias)
		}
		if zone != "" {
			parts = append(parts, zone)
		}
		if len(parts) > 0 {
			label = name + " - " + strings.Join(parts, " · ")
		}

		add(name, label)
	}

	return options
}

func extractAnyMapItems(raw any) []map[string]any {
	switch v := raw.(type) {
	case []map[string]any:
		return v
	case []any:
		items := make([]map[string]any, 0, len(v))
		for _, entry := range v {
			if m, ok := entry.(map[string]any); ok {
				items = append(items, m)
			}
		}
		return items
	case map[string]any:
		if data, ok := v["data"].([]any); ok {
			items := make([]map[string]any, 0, len(data))
			for _, entry := range data {
				if m, ok := entry.(map[string]any); ok {
					items = append(items, m)
				}
			}
			return items
		}
		if data, ok := v["data"].(map[string]any); ok {
			return []map[string]any{data}
		}
	}

	return nil
}

func mergeDeploymentNetworkOptions(base []DeploymentNetworkOption, extra ...DeploymentNetworkOption) []DeploymentNetworkOption {
	seen := make(map[string]struct{}, len(base)+len(extra))
	merged := make([]DeploymentNetworkOption, 0, len(base)+len(extra))

	appendOption := func(option DeploymentNetworkOption) {
		value := strings.TrimSpace(option.Value)
		if value == "" {
			return
		}
		if _, ok := seen[value]; ok {
			return
		}
		seen[value] = struct{}{}
		option.Value = value
		option.Label = strings.TrimSpace(option.Label)
		merged = append(merged, option)
	}

	for _, option := range base {
		appendOption(option)
	}
	for _, option := range extra {
		appendOption(option)
	}

	return merged
}

func firstMapString(m map[string]any, keys ...string) string {
	for _, key := range keys {
		if value, ok := m[key].(string); ok && strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}
