package cloudinit

import (
	"context"
	"errors"
	"fmt"

	"github.com/h4k4ri/astronomican/backend/internal/shared/logger"
)

func (s *Service) runTemplateJob(ctx context.Context, templateID, jobID string) {
	job, err := s.repo.GetJob(ctx, jobID)
	if err != nil || job == nil {
		logger.Warn("cloudinit template job %s could not be loaded: %v", jobID, err)
		return
	}

	template, err := s.repo.GetTemplate(ctx, templateID)
	if err != nil || template == nil {
		_ = s.setJobFailed(ctx, job, "Failed to load template", fmt.Errorf("template not found"))
		return
	}

	_, _, err = s.resolveTemplateNode(ctx, template.ConnectionID, template.NodeID)
	if err != nil {
		_ = s.setJobFailed(ctx, job, "Failed to resolve template node", err)
		s.setTemplateState(ctx, templateID, "error", "", err.Error())
		return
	}

	exec := s.executorFor(ctx, template.ConnectionID, template.NodeName)
	if a, ok := exec.(*agentExecutor); ok {
		a.jobID = job.ID
	}
	hooks := StepHooks{
		Progress: func(stage, message string, progress int, upid string) {
			if progress < job.Progress {
				progress = job.Progress
			}
			if err := s.setJobRunning(ctx, job, message, progress); err != nil {
				logger.Warn("failed to update job %s: %v", job.ID, err)
			}
			if stage != "" {
				s.setTemplateState(ctx, templateID, templateStage(stage), upid, "")
			}
		},
		Task: func(upid string) {
			job.ProxmoxTaskUPID = upid
			if err := s.repo.UpdateJob(ctx, job); err != nil {
				logger.Warn("failed to persist task upid for job %s: %v", job.ID, err)
			}
		},
	}
	if err := s.repo.UpdateTemplateStatus(ctx, templateID, "downloading", "", ""); err != nil {
		logger.Warn("failed to update template %s status: %v", templateID, err)
	}
	if err := exec.CreateTemplate(ctx, template, hooks); err != nil {
		message := "Template creation failed"
		var se *StepError
		if errors.As(err, &se) {
			message, err = se.Message, se.Err
		}
		_ = s.setJobFailed(ctx, job, message, err)
		s.setTemplateState(ctx, templateID, "error", "", err.Error())
		return
	}

	if err := s.repo.UpdateTemplateStatus(ctx, templateID, "active", "", ""); err != nil {
		logger.Warn("failed to update template %s status: %v", templateID, err)
	}
	done := "Template created successfully"
	if exec.Kind() == "agent" {
		done += " (via node agent)"
	}
	_ = s.setJobCompleted(ctx, job, done, 100)
}

// templateStage maps agent stages onto the template status column (20 chars).
func templateStage(stage string) string {
	switch stage {
	case "downloading", "verifying":
		return "downloading"
	case "error", "active":
		return stage
	default:
		return "creating"
	}
}

func buildTemplateCommand(template *Template, downloadPath string) string {
	templateName := shellQuote(template.Name)
	sourceURL := shellQuote(template.SourceURL)
	filePath := shellQuote(downloadPath)
	targetStorage := shellQuote(template.TargetStorageID)
	bridge := shellQuote(defaultString(template.Bridge, defaultTemplateBridge))

	return fmt.Sprintf(`
set -eu
DOWNLOAD_PATH=%s
SOURCE_URL=%s
TEMPLATE_NAME=%s
TARGET_STORAGE=%s
BRIDGE=%s
VMID=%d
CPU_CORES=%d
MEMORY_MB=%d

mkdir -p "$(dirname "$DOWNLOAD_PATH")"

if command -v curl >/dev/null 2>&1; then
  curl -fL --retry 3 --connect-timeout 30 -o "$DOWNLOAD_PATH" "$SOURCE_URL"
elif command -v wget >/dev/null 2>&1; then
  wget -O "$DOWNLOAD_PATH" "$SOURCE_URL"
else
  echo "curl or wget is required on the node" >&2
  exit 1
fi

if [ "$(id -u)" -eq 0 ]; then
  QM="qm"
else
  QM="sudo -n qm"
fi

$QM create "$VMID" \
  --name "$TEMPLATE_NAME" \
  --cores "$CPU_CORES" \
  --memory "$MEMORY_MB" \
  --ostype l26 \
  --net0 "virtio,bridge=$BRIDGE" \
  --scsihw virtio-scsi-pci \
  --serial0 socket \
  --agent enabled=1

$QM importdisk "$VMID" "$DOWNLOAD_PATH" "$TARGET_STORAGE"
$QM set "$VMID" --scsi0 "${TARGET_STORAGE}:vm-${VMID}-disk-0"
$QM set "$VMID" --boot order=scsi0
$QM template "$VMID"
rm -f "$DOWNLOAD_PATH"
`, filePath, sourceURL, templateName, targetStorage, bridge, template.VMID, template.CPUCores, template.MemoryMB)
}

// setTemplateState records the template status; a failed write is logged,
// since it leaves the template showing a state it is no longer in.
func (s *Service) setTemplateState(ctx context.Context, templateID, status, upid, errMessage string) {
	if err := s.repo.UpdateTemplateStatus(ctx, templateID, status, upid, errMessage); err != nil {
		logger.Warn("failed to update template %s status: %v", templateID, err)
	}
}
