package agents

import (
	"context"
	"errors"
	"sort"
	"sync"
	"time"

	"github.com/google/uuid"
)

type memNode struct{ name, connID string }

// memStore is an in-memory Store for tests.
type memStore struct {
	mu     sync.Mutex
	caCert string
	caKey  string
	nodes  map[string]memNode
	tokens map[string]*EnrollmentToken // by hash
	agents map[string]*Agent
	jobs   map[string]*AgentJob
}

func newMemStore() *memStore {
	return &memStore{nodes: map[string]memNode{}, tokens: map[string]*EnrollmentToken{}, agents: map[string]*Agent{}, jobs: map[string]*AgentJob{}}
}

func (m *memStore) addNode(name, connID string) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	id := uuid.NewString()
	m.nodes[id] = memNode{name, connID}
	return id
}

func (m *memStore) LoadCA(context.Context) (string, string, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.caCert, m.caKey, m.caCert != "", nil
}

func (m *memStore) SaveCA(_ context.Context, c, k, _ string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.caCert == "" {
		m.caCert, m.caKey = c, k
	}
	return nil
}

func (m *memStore) CreateEnrollmentToken(_ context.Context, t *EnrollmentToken) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.nodes[t.NodeID]; !ok {
		return errors.New("violates foreign key constraint")
	}
	t.ID = uuid.NewString()
	t.CreatedAt = time.Now()
	cp := *t
	m.tokens[t.TokenHash] = &cp
	return nil
}

func (m *memStore) ListEnrollmentTokens(context.Context) ([]EnrollmentToken, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []EnrollmentToken{}
	for _, t := range m.tokens {
		out = append(out, *t)
	}
	return out, nil
}

func (m *memStore) DeleteEnrollmentToken(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for h, t := range m.tokens {
		if t.ID == id {
			delete(m.tokens, h)
			return nil
		}
	}
	return ErrNotFound
}

func (m *memStore) usable(hash string, now time.Time) *EnrollmentToken {
	t := m.tokens[hash]
	if t == nil || t.UsedAt != nil || !now.Before(t.ExpiresAt) {
		return nil
	}
	return t
}

func (m *memStore) PeekEnrollmentToken(_ context.Context, hash string, now time.Time) (*EnrollmentToken, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t := m.usable(hash, now)
	if t == nil {
		return nil, ErrTokenInvalid
	}
	cp := *t
	cp.NodeName = m.nodes[t.NodeID].name
	return &cp, nil
}

func (m *memStore) ConsumeEnrollmentToken(_ context.Context, hash string, now time.Time, a *Agent) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	t := m.usable(hash, now)
	if t == nil {
		return ErrTokenInvalid
	}
	t.UsedAt = &now
	t.AgentID = a.ID
	for _, old := range m.agents {
		if old.NodeID == t.NodeID && !old.Revoked {
			old.Revoked = true
		}
	}
	a.NodeID = t.NodeID
	cp := *a
	cp.CreatedAt, cp.UpdatedAt = now, now
	m.agents[a.ID] = &cp
	return nil
}

func (m *memStore) fill(a *Agent) Agent {
	cp := *a
	n := m.nodes[a.NodeID]
	cp.NodeName, cp.ConnectionID = n.name, n.connID
	return cp
}

func (m *memStore) GetAgent(_ context.Context, id string) (*Agent, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a := m.agents[id]
	if a == nil {
		return nil, ErrNotFound
	}
	cp := m.fill(a)
	return &cp, nil
}

func (m *memStore) ListAgents(context.Context) ([]Agent, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []Agent{}
	for _, a := range m.agents {
		out = append(out, m.fill(a))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	return out, nil
}

func (m *memStore) ActiveAgentForNode(_ context.Context, connID, nodeName string) (*Agent, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, a := range m.agents {
		n := m.nodes[a.NodeID]
		if !a.Revoked && n.connID == connID && n.name == nodeName {
			cp := m.fill(a)
			return &cp, nil
		}
	}
	return nil, ErrNotFound
}

func (m *memStore) RotateAgentCert(_ context.Context, id, serial string, notAfter time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	a := m.agents[id]
	if a == nil || a.Revoked {
		return ErrAgentRevoked
	}
	prev := a.CertNotAfter
	a.PrevCertSerial, a.PrevCertNotAfter = a.CertSerial, &prev
	a.CertSerial, a.CertNotAfter = serial, notAfter
	return nil
}

func (m *memStore) SetAgentSeen(_ context.Context, id, status, hostname, version, ip string, at time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if a := m.agents[id]; a != nil {
		a.Status = status
		a.LastSeenAt = &at
		if version != "" {
			a.Version = version
		}
	}
	return nil
}

func (m *memStore) MarkAllOffline(context.Context) error { return nil }

func (m *memStore) RevokeAgent(_ context.Context, id, _ string, at time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	a := m.agents[id]
	if a == nil {
		return ErrNotFound
	}
	a.Revoked, a.RevokedAt = true, &at
	a.TokenHash, a.PrevTokenHash, a.PrevTokenExpiresAt, a.TokenRotationID = "", "", nil, ""
	return nil
}

func (m *memStore) RotateAgentToken(_ context.Context, id, newHash string, prevExpires *time.Time, delivery, rotationID, _ string, at time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	a := m.agents[id]
	if a == nil || a.Revoked {
		return ErrAgentRevoked
	}
	if prevExpires != nil {
		a.PrevTokenHash = a.TokenHash
	} else {
		a.PrevTokenHash = ""
	}
	a.PrevTokenExpiresAt = prevExpires
	a.TokenHash, a.TokenDelivery, a.TokenRotationID, a.TokenRotatedAt = newHash, delivery, rotationID, &at
	return nil
}

func (m *memStore) AckAgentToken(_ context.Context, id, rotationID string, _ time.Time) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	a := m.agents[id]
	if a == nil || a.Revoked || a.TokenRotationID != rotationID || a.TokenDelivery != "stream_pending" {
		return false, nil
	}
	a.PrevTokenHash, a.PrevTokenExpiresAt, a.TokenDelivery = "", nil, "stream_acked"
	return true, nil
}

func (m *memStore) DeleteAgent(_ context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.agents, id)
	return nil
}

func (m *memStore) CreateAgentJob(_ context.Context, j *AgentJob) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	j.ID = uuid.NewString()
	j.CreatedAt = time.Now()
	cp := *j
	m.jobs[j.ID] = &cp
	return nil
}

func (m *memStore) UpdateAgentJob(_ context.Context, j *AgentJob) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := *j
	m.jobs[j.ID] = &cp
	return nil
}

func (m *memStore) ListAgentJobs(_ context.Context, agentID string, _ int) ([]AgentJob, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := []AgentJob{}
	for _, j := range m.jobs {
		if agentID == "" || j.AgentID == agentID {
			out = append(out, *j)
		}
	}
	return out, nil
}

func (m *memStore) FailInterruptedJobs(context.Context) (int64, error) { return 0, nil }

func (m *memStore) job(id string) AgentJob {
	m.mu.Lock()
	defer m.mu.Unlock()
	return *m.jobs[id]
}
