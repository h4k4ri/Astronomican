package cloudinit

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/h4k4ri/astronomican/backend/internal/shared/logger"
)

func (s *Service) runDeploymentJob(ctx context.Context, deploymentID, jobID, password string) {
	job, err := s.repo.GetJob(ctx, jobID)
	if err != nil || job == nil {
		logger.Warn("cloudinit deploy job %s could not be loaded: %v", jobID, err)
		return
	}

	deployment, err := s.repo.GetDeployment(ctx, deploymentID)
	if err != nil || deployment == nil {
		_ = s.setJobFailed(ctx, job, "Failed to load deployment", fmt.Errorf("deployment not found"))
		return
	}

	sourceStorageID := strings.TrimSpace(deployment.SourceStorageID)
	sourceVolumeID := strings.TrimSpace(deployment.SourceVolumeID)
	if (sourceStorageID == "" || sourceVolumeID == "") && strings.TrimSpace(deployment.ImageID) != "" {
		image, err := s.repo.GetImage(ctx, deployment.ImageID)
		if err != nil || image == nil {
			_ = s.setJobFailed(ctx, job, "Failed to load image", fmt.Errorf("image not found"))
			s.setDeploymentState(ctx, deploymentID, "error", "", "image not found")
			return
		}
		if sourceStorageID == "" {
			sourceStorageID = image.SourceStorageID
		}
		if sourceVolumeID == "" {
			sourceVolumeID = image.SourceVolumeID
		}
	}
	if sourceStorageID == "" || sourceVolumeID == "" {
		_ = s.setJobFailed(ctx, job, "Failed to resolve source volume", fmt.Errorf("source storage or volume not set"))
		s.setDeploymentState(ctx, deploymentID, "error", "", "source storage or volume not set")
		return
	}

	exec := s.executorFor(ctx, deployment.ConnectionID, deployment.NodeName)
	if a, ok := exec.(*agentExecutor); ok {
		a.jobID = job.ID
	}
	hooks := s.deploymentHooks(ctx, job, deploymentID)
	src := SourceVolume{StorageID: sourceStorageID, VolumeID: sourceVolumeID}
	if err := exec.DeployVM(ctx, deployment, src, password, hooks); err != nil {
		s.failDeploymentJob(ctx, job, deploymentID, "Deployment failed", err)
		return
	}

	s.setDeploymentState(ctx, deploymentID, "running", job.ProxmoxTaskUPID, "")
	_ = s.setJobCompleted(ctx, job, deploymentCompletedMessage(exec), 100)
}

func deploymentCompletedMessage(exec NodeExecutor) string {
	if exec.Kind() == "agent" {
		return "Deployment completed successfully (via node agent)"
	}
	return "Deployment completed successfully"
}

// deploymentStages are the deployment statuses an executor may report.
var deploymentStages = map[string]bool{
	"creating": true, "importing_disk": true, "configuring": true, "resizing": true, "starting": true,
}

// deploymentHooks write executor progress into the job and the deployment.
func (s *Service) deploymentHooks(ctx context.Context, job *Job, deploymentID string) StepHooks {
	return StepHooks{
		Progress: func(stage, message string, progress int, upid string) {
			if stage == "running" {
				return // final state is written by the caller
			}
			if progress < job.Progress {
				progress = job.Progress
			}
			if err := s.setJobRunning(ctx, job, message, progress); err != nil {
				logger.Warn("failed to update job %s: %v", job.ID, err)
			}
			if upid == "" {
				upid = job.ProxmoxTaskUPID
			}
			if deploymentStages[stage] {
				s.setDeploymentState(ctx, deploymentID, stage, upid, "")
			}
		},
		Task: func(upid string) {
			if upid == job.ProxmoxTaskUPID {
				return
			}
			job.ProxmoxTaskUPID = upid
			if err := s.repo.UpdateJob(ctx, job); err != nil {
				logger.Warn("failed to persist task upid for job %s: %v", job.ID, err)
			}
		},
		OwnVM: func(owned bool) error {
			err := s.repo.SetDeploymentVMCreated(ctx, deploymentID, owned)
			if err != nil && !owned {
				logger.Warn("failed to clear vm ownership of deployment %s: %v", deploymentID, err)
			}
			return err
		},
	}
}

// failDeploymentJob records a failed executor step on the job and deployment.
func (s *Service) failDeploymentJob(ctx context.Context, job *Job, deploymentID, fallback string, err error) {
	message, upid := fallback, job.ProxmoxTaskUPID
	var se *StepError
	if errors.As(err, &se) {
		message = se.Message
		if se.UPID != "" {
			upid = se.UPID
		}
		err = se.Err
	}
	_ = s.setJobFailed(ctx, job, message, err)
	s.setDeploymentState(ctx, deploymentID, "error", upid, err.Error())
}

func (s *Service) runStartStopDeleteJob(ctx context.Context, deploymentID, jobID, targetStatus string) {
	job, err := s.repo.GetJob(ctx, jobID)
	if err != nil || job == nil {
		logger.Warn("cloudinit action job %s could not be loaded: %v", jobID, err)
		return
	}

	deployment, err := s.repo.GetDeployment(ctx, deploymentID)
	if err != nil || deployment == nil {
		_ = s.setJobFailed(ctx, job, "Failed to load deployment", fmt.Errorf("deployment not found"))
		return
	}

	if targetStatus != "deleted" && !deployment.VMCreated {
		_ = s.setJobFailed(ctx, job, "Deployment has no virtual machine", ErrNoVM)
		return
	}

	exec := s.executorFor(ctx, deployment.ConnectionID, deployment.NodeName)
	if a, ok := exec.(*agentExecutor); ok {
		a.jobID = job.ID
	}
	hooks := s.deploymentHooks(ctx, job, deploymentID)
	hooks.Progress = nil // start/stop/delete report their own states
	via := ""
	if exec.Kind() == "agent" {
		via = " (via node agent)"
	}

	switch targetStatus {
	case "running":
		if err := s.setJobRunning(ctx, job, "Starting virtual machine"+via, 20); err != nil {
			logger.Warn("failed to update job %s: %v", job.ID, err)
		}
		s.setDeploymentState(ctx, deploymentID, "starting", "", "")
		if err := exec.StartVM(ctx, deployment, hooks); err != nil {
			s.failDeploymentJob(ctx, job, deploymentID, "VM start failed", err)
			return
		}
		s.setDeploymentState(ctx, deploymentID, "running", job.ProxmoxTaskUPID, "")
		_ = s.setJobCompleted(ctx, job, "VM started successfully"+via, 100)
	case "stopped":
		if err := s.setJobRunning(ctx, job, "Stopping virtual machine"+via, 20); err != nil {
			logger.Warn("failed to update job %s: %v", job.ID, err)
		}
		s.setDeploymentState(ctx, deploymentID, "stopping", "", "")
		if err := exec.StopVM(ctx, deployment, hooks); err != nil {
			s.failDeploymentJob(ctx, job, deploymentID, "VM stop failed", err)
			return
		}
		s.setDeploymentState(ctx, deploymentID, "stopped", job.ProxmoxTaskUPID, "")
		_ = s.setJobCompleted(ctx, job, "VM stopped successfully"+via, 100)
	case "deleted":
		if err := s.setJobRunning(ctx, job, "Removing virtual machine"+via, 20); err != nil {
			logger.Warn("failed to update job %s: %v", job.ID, err)
		}
		s.setDeploymentState(ctx, deploymentID, "deleting", "", "")
		// A deployment that never created its VM must not delete whatever guest
		// happens to use the same VMID.
		if !deployment.VMCreated {
			if err := s.repo.MarkDeploymentDeleted(ctx, deploymentID); err != nil {
				logger.Warn("failed to mark deployment %s deleted: %v", deploymentID, err)
			}
			_ = s.setJobCompleted(ctx, job, "Deployment removed; it had not created a VM, so nothing was deleted on Proxmox", 100)
			return
		}
		if err := exec.DeleteVM(ctx, deployment, hooks); err != nil {
			if errors.Is(err, ErrVMGone) {
				if err := s.repo.MarkDeploymentDeleted(ctx, deploymentID); err != nil {
					logger.Warn("failed to mark deployment %s deleted: %v", deploymentID, err)
				}
				_ = s.setJobCompleted(ctx, job, "VM was already gone; deployment removed", 100)
				return
			}
			s.failDeploymentJob(ctx, job, deploymentID, "VM delete failed", err)
			return
		}
		if err := s.repo.MarkDeploymentDeleted(ctx, deploymentID); err != nil {
			logger.Warn("failed to mark deployment %s deleted: %v", deploymentID, err)
		}
		_ = s.setJobCompleted(ctx, job, "VM deleted successfully"+via, 100)
	default:
		_ = s.setJobFailed(ctx, job, "Unsupported action", fmt.Errorf("unsupported target status %s", targetStatus))
	}
}
