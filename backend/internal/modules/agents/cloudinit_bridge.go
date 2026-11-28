package agents

import (
	"context"
	"errors"
	"fmt"

	"github.com/h4k4ri/astronomican/backend/internal/modules/cloudinit"
	agentv1 "github.com/h4k4ri/astronomican/backend/proto/agent/v1"
)

// CloudInitRunner adapts the service to cloudinit.AgentRunner.
type CloudInitRunner struct{ svc *Service }

func (s *Service) CloudInitRunner() *CloudInitRunner { return &CloudInitRunner{svc: s} }

var _ cloudinit.AgentRunner = (*CloudInitRunner)(nil)

func (c *CloudInitRunner) AgentForNode(ctx context.Context, connectionID, nodeName string) (string, error) {
	a, err := c.svc.OnlineAgentForNode(ctx, connectionID, nodeName)
	if errors.Is(err, ErrNotFound) || errors.Is(err, ErrAgentOffline) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return a.ID, nil
}

func (c *CloudInitRunner) RunAgentJob(ctx context.Context, agentID string, req *agentv1.JobRequest, cloudinitJobID string, onUpdate func(*agentv1.JobUpdate)) (*agentv1.JobResult, error) {
	res, err := c.svc.RunJob(ctx, agentID, req, JobMeta{CloudInitJobID: cloudinitJobID}, onUpdate)
	if err != nil && errors.Is(err, ErrNotDispatched) {
		return nil, fmt.Errorf("%w: %v", cloudinit.ErrAgentJobNotSent, err)
	}
	return res, err
}
