package memory

import (
	"context"
	"github.com/example/agent-foundation/pkg/contracts"
	"strings"
	"sync"
)

type SearchRequest struct {
	TenantID, BusinessID, AgentID, Namespace, Query string
	Limit                                           int
}
type Manager struct {
	mu      sync.RWMutex
	records []contracts.MemoryRecord
}

func NewManager() *Manager { return &Manager{} }
func (m *Manager) Search(ctx context.Context, req SearchRequest) ([]contracts.MemoryRecord, error) {
	_ = ctx
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := []contracts.MemoryRecord{}
	for _, r := range m.records {
		if r.TenantID == req.TenantID && r.BusinessID == req.BusinessID && r.AgentID == req.AgentID && r.Namespace == req.Namespace && (req.Query == "" || strings.Contains(strings.ToLower(r.Content), strings.ToLower(req.Query))) {
			out = append(out, r)
			if req.Limit > 0 && len(out) >= req.Limit {
				break
			}
		}
	}
	return out, nil
}
func (m *Manager) Save(ctx context.Context, record contracts.MemoryRecord) error {
	_ = ctx
	m.mu.Lock()
	defer m.mu.Unlock()
	m.records = append(m.records, record)
	return nil
}
