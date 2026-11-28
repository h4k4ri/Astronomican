package cloudinit

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/h4k4ri/astronomican/backend/internal/modules/nodes"
	"github.com/h4k4ri/astronomican/backend/internal/modules/proxmox"
)

const defaultTemplateBridge = "vmbr0"

func (s *Service) ListTemplates(ctx context.Context) ([]Template, error) {
	return s.repo.ListTemplates(ctx)
}

func (s *Service) GetTemplate(ctx context.Context, id string) (*Template, error) {
	template, err := s.repo.GetTemplate(ctx, id)
	if err != nil {
		return nil, err
	}
	if template == nil {
		return nil, errors.New("template not found")
	}
	return template, nil
}

func (s *Service) CreateTemplate(ctx context.Context, req *CreateTemplateRequest) (*TemplateActionResponse, error) {
	if err := validateCreateTemplateRequest(req); err != nil {
		return nil, err
	}

	node, conn, err := s.resolveTemplateNode(ctx, req.ConnectionID, req.NodeID)
	if err != nil {
		return nil, err
	}

	bundle, err := s.newProxmoxClient(ctx, conn.ID)
	if err != nil {
		return nil, err
	}

	vmid := req.VMID
	if vmid <= 0 {
		vmid, err = bundle.getNextVMID(ctx)
		if err != nil {
			return nil, fmt.Errorf("failed to allocate vmid: %w", err)
		}
	} else {
		cluster, err := bundle.client.Client.Cluster(ctx)
		if err != nil {
			return nil, fmt.Errorf("failed to check vmid: %w", err)
		}
		ok, err := cluster.CheckID(ctx, vmid)
		if err != nil {
			return nil, fmt.Errorf("failed to validate vmid: %w", err)
		}
		if !ok {
			return nil, fmt.Errorf("vmid %d is already in use", vmid)
		}
	}

	downloadPath := normalizeDownloadPath(req.DownloadPath, req.SourceURL)

	template := &Template{
		Name:            strings.TrimSpace(req.Name),
		ConnectionID:    conn.ID,
		NodeID:          node.ID,
		NodeName:        node.NodeName,
		VMID:            vmid,
		SourceURL:       strings.TrimSpace(req.SourceURL),
		DownloadPath:    downloadPath,
		Checksum:        normalizeChecksum(req.Checksum),
		TargetStorageID: strings.TrimSpace(req.TargetStorageID),
		Bridge:          defaultString(strings.TrimSpace(req.Bridge), defaultTemplateBridge),
		CPUCores:        defaultInt(req.CPUCores, 2),
		MemoryMB:        defaultInt(req.MemoryMB, 2048),
		Status:          "pending",
	}

	if err := s.repo.CreateTemplate(ctx, template); err != nil {
		return nil, err
	}

	job := &Job{
		Type:         "cloudinit.template",
		Status:       "pending",
		ResourceType: "cloudinit_template",
		ResourceID:   template.ID,
		Message:      "Template queued",
		Progress:     0,
	}
	if err := s.repo.CreateJob(ctx, job); err != nil {
		return nil, err
	}

	go s.runTemplateJob(context.Background(), template.ID, job.ID)

	return &TemplateActionResponse{
		JobID:      job.ID,
		TemplateID: template.ID,
		VMID:       template.VMID,
		Status:     template.Status,
	}, nil
}

func (s *Service) DeleteTemplate(ctx context.Context, id string) error {
	template, err := s.repo.GetTemplate(ctx, id)
	if err != nil {
		return err
	}
	if template == nil {
		return errors.New("template not found")
	}

	exec := s.executorFor(ctx, template.ConnectionID, template.NodeName)
	if err := exec.DeleteTemplate(ctx, template); err != nil {
		return err
	}

	return s.repo.DeleteTemplate(ctx, id)
}

func validateCreateTemplateRequest(req *CreateTemplateRequest) error {
	if req == nil {
		return errors.New("request is required")
	}
	if strings.TrimSpace(req.Name) == "" {
		return errors.New("name is required")
	}
	if strings.TrimSpace(req.ConnectionID) == "" {
		return errors.New("connection_id is required")
	}
	if strings.TrimSpace(req.NodeID) == "" {
		return errors.New("node_id is required")
	}
	if strings.TrimSpace(req.SourceURL) == "" {
		return errors.New("source_url is required")
	}
	if strings.TrimSpace(req.DownloadPath) == "" {
		return errors.New("download_path is required")
	}
	if strings.TrimSpace(req.TargetStorageID) == "" {
		return errors.New("target_storage_id is required")
	}
	if c := strings.TrimSpace(req.Checksum); c != "" && !validChecksum(normalizeChecksum(c)) {
		return errors.New("checksum must be sha256:<64 hex> or sha512:<128 hex>")
	}
	if req.VMID < 0 {
		return errors.New("vmid must be greater than or equal to 0")
	}
	if req.CPUCores < 0 {
		return errors.New("cpu_cores must be greater than or equal to 0")
	}
	if req.MemoryMB < 0 {
		return errors.New("memory_mb must be greater than or equal to 0")
	}
	return nil
}

func defaultInt(value, fallback int) int {
	if value <= 0 {
		return fallback
	}
	return value
}

func (s *Service) resolveTemplateNode(ctx context.Context, connectionID, nodeID string) (*nodes.Node, *proxmox.Connection, error) {
	node, err := s.nodesRepo.GetByID(ctx, nodeID)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to get node: %w", err)
	}
	if node == nil {
		return nil, nil, errors.New("node not found")
	}

	conn, err := s.proxmoxRepo.GetByID(ctx, connectionID)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to get connection: %w", err)
	}
	if conn == nil {
		return nil, nil, errors.New("connection not found")
	}
	if conn.ID != node.ProxmoxConnectionID {
		return nil, nil, errors.New("node does not belong to the selected connection")
	}

	return node, conn, nil
}

func normalizeChecksum(c string) string {
	return strings.ToLower(strings.TrimSpace(c))
}

func validChecksum(c string) bool {
	algo, hexPart, ok := strings.Cut(c, ":")
	if !ok {
		return false
	}
	want := map[string]int{"sha256": 64, "sha512": 128}[algo]
	if want == 0 || len(hexPart) != want {
		return false
	}
	for _, r := range hexPart {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f') {
			return false
		}
	}
	return true
}
