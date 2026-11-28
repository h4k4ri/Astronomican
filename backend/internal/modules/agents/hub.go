package agents

import (
	"context"
	"sync"

	agentv1 "github.com/h4k4ri/astronomican/backend/proto/agent/v1"
)

// jobEvent is one message from the agent about a running job.
type jobEvent struct {
	update *agentv1.JobUpdate
	log    *agentv1.JobLog
}

type pendingJob struct {
	events chan jobEvent
	result chan *agentv1.JobResult
	// done is closed with err set when the connection goes away first.
	done chan struct{}
	err  error
}

// agentConn is one live Connect stream.
type agentConn struct {
	agentID string
	serial  string
	out     chan *agentv1.ServerMessage
	cancel  context.CancelCauseFunc

	mu     sync.Mutex
	jobs   map[string]*pendingJob
	closed bool
}

func newAgentConn(agentID, serial string, cancel context.CancelCauseFunc) *agentConn {
	return &agentConn{
		agentID: agentID,
		serial:  serial,
		out:     make(chan *agentv1.ServerMessage, 64),
		cancel:  cancel,
		jobs:    map[string]*pendingJob{},
	}
}

// kickError is the cancel cause when the server closes a stream on purpose.
type kickError struct{ reason string }

func (e *kickError) Error() string { return e.reason }

func (c *agentConn) kick(reason string) { c.cancel(&kickError{reason: reason}) }

// send queues a message for the stream, failing if the stream is gone.
func (c *agentConn) send(ctx context.Context, m *agentv1.ServerMessage) error {
	c.mu.Lock()
	closed := c.closed
	c.mu.Unlock()
	if closed {
		return ErrAgentOffline
	}
	select {
	case c.out <- m:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (c *agentConn) addJob(id string) (*pendingJob, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return nil, ErrAgentOffline
	}
	p := &pendingJob{
		events: make(chan jobEvent, 256),
		result: make(chan *agentv1.JobResult, 1),
		done:   make(chan struct{}),
	}
	c.jobs[id] = p
	return p, nil
}

func (c *agentConn) removeJob(id string) {
	c.mu.Lock()
	delete(c.jobs, id)
	c.mu.Unlock()
}

func (c *agentConn) job(id string) *pendingJob {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.jobs[id]
}

func (c *agentConn) runningJobs() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.jobs)
}

// shutdown fails every pending job; called once the stream has ended.
func (c *agentConn) shutdown(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return
	}
	c.closed = true
	for id, p := range c.jobs {
		p.err = err
		close(p.done)
		delete(c.jobs, id)
	}
}

// route delivers an agent message to the job it belongs to. Messages for
// unknown jobs (e.g. already timed out) are dropped. Progress is dropped
// rather than blocking the stream if the consumer falls behind.
func (c *agentConn) route(m *agentv1.AgentMessage) {
	switch p := m.Payload.(type) {
	case *agentv1.AgentMessage_JobUpdate:
		if j := c.job(p.JobUpdate.GetJobId()); j != nil {
			select {
			case j.events <- jobEvent{update: p.JobUpdate}:
			default:
			}
		}
	case *agentv1.AgentMessage_JobLog:
		if j := c.job(p.JobLog.GetJobId()); j != nil {
			select {
			case j.events <- jobEvent{log: p.JobLog}:
			default:
			}
		}
	case *agentv1.AgentMessage_JobResult:
		if j := c.job(p.JobResult.GetJobId()); j != nil {
			select {
			case j.result <- p.JobResult:
			default:
			}
		}
	}
}

// Hub tracks the live agent streams.
type Hub struct {
	mu    sync.Mutex
	conns map[string]*agentConn
}

func NewHub() *Hub { return &Hub{conns: map[string]*agentConn{}} }

// register makes c the agent's live stream, kicking a previous one.
func (h *Hub) register(c *agentConn) {
	h.mu.Lock()
	old := h.conns[c.agentID]
	h.conns[c.agentID] = c
	h.mu.Unlock()
	if old != nil {
		old.kick("replaced by a newer connection")
	}
}

// unregister removes c if it is still the agent's live stream.
func (h *Hub) unregister(c *agentConn) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.conns[c.agentID] == c {
		delete(h.conns, c.agentID)
		return true
	}
	return false
}

func (h *Hub) get(agentID string) *agentConn {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.conns[agentID]
}

// Online reports whether the agent has a live stream.
func (h *Hub) Online(agentID string) bool { return h.get(agentID) != nil }

// Kick closes the agent's live stream, if any.
func (h *Hub) Kick(agentID, reason string) {
	if c := h.get(agentID); c != nil {
		c.kick(reason)
	}
}
