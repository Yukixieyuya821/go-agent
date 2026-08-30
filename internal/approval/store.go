package approval

import (
	"fmt"
	"github.com/example/agent-foundation/pkg/contracts"
	"sync"
	"time"
)

type Store struct {
	mu    sync.RWMutex
	items map[string]*contracts.ApprovalRequest
}

func NewStore() *Store { return &Store{items: map[string]*contracts.ApprovalRequest{}} }
func (s *Store) Create(a contracts.ApprovalRequest) *contracts.ApprovalRequest {
	s.mu.Lock()
	defer s.mu.Unlock()
	if a.ID == "" {
		a.ID = fmt.Sprintf("approval-%d", time.Now().UnixNano())
	}
	if a.Status == "" {
		a.Status = contracts.ApprovalPending
	}
	if a.ExpiresAt.IsZero() {
		a.ExpiresAt = time.Now().Add(15 * time.Minute)
	}
	v := a
	s.items[a.ID] = &v
	return &v
}
func (s *Store) Get(id string) (*contracts.ApprovalRequest, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	a, ok := s.items[id]
	if !ok {
		return nil, false
	}
	v := *a
	return &v, true
}
func (s *Store) Decide(id string, status contracts.ApprovalStatus, by, reason string) (*contracts.ApprovalRequest, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.items[id]
	if !ok {
		return nil, fmt.Errorf("approval not found")
	}
	if a.Status != contracts.ApprovalPending {
		return nil, fmt.Errorf("approval already decided")
	}
	if time.Now().After(a.ExpiresAt) {
		a.Status = contracts.ApprovalExpired
		return nil, fmt.Errorf("approval expired")
	}
	now := time.Now()
	a.Status = status
	a.DecidedBy = by
	a.DecidedAt = &now
	a.Reason = reason
	v := *a
	return &v, nil
}
