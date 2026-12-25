package agent

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
	"sync"
	"time"
)

// MemoryRunStore is the default in-process store. It keeps runs, audit entries
// and delegation policies behind an interface so PostgreSQL can be added
// without changing the API surface.
type MemoryRunStore struct {
	mu       sync.RWMutex
	runs     map[string]Run
	audit    []AuditEntry
	policies map[string]DelegationPolicy
}

func NewMemoryRunStore() *MemoryRunStore {
	return &MemoryRunStore{
		runs:     map[string]Run{},
		policies: map[string]DelegationPolicy{},
	}
}

func (s *MemoryRunStore) CreateRun(_ context.Context, run Run) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.runs[run.ID]; exists {
		return ErrRunNotFound
	}
	s.runs[run.ID] = cloneRun(run)
	return nil
}

func (s *MemoryRunStore) GetRun(_ context.Context, id string) (Run, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	run, ok := s.runs[id]
	if !ok {
		return Run{}, ErrRunNotFound
	}
	return cloneRun(run), nil
}

func (s *MemoryRunStore) UpdateRun(_ context.Context, id string, fn func(*Run) error) (Run, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	run, ok := s.runs[id]
	if !ok {
		return Run{}, ErrRunNotFound
	}
	next := cloneRun(run)
	if err := fn(&next); err != nil {
		return Run{}, err
	}
	next.UpdatedAt = time.Now().UTC()
	s.runs[id] = next
	return cloneRun(next), nil
}

func (s *MemoryRunStore) ListRuns(_ context.Context, roomID string, filter ListFilter) ([]Run, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Run, 0)
	for _, run := range s.runs {
		if roomID != "" && run.RoomID != roomID {
			continue
		}
		if filter.Scenario != "" && run.Scenario != filter.Scenario {
			continue
		}
		if filter.Status != "" && string(run.Status) != filter.Status {
			continue
		}
		out = append(out, cloneRun(run))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	if filter.Limit > 0 && len(out) > filter.Limit {
		out = out[:filter.Limit]
	}
	return out, nil
}

func (s *MemoryRunStore) AppendAudit(_ context.Context, entry AuditEntry) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.audit = append(s.audit, cloneAudit(entry))
	if len(s.audit) > 5000 {
		s.audit = s.audit[len(s.audit)-5000:]
	}
	return nil
}

func (s *MemoryRunStore) ListAudit(_ context.Context, roomID string, limit int) ([]AuditEntry, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]AuditEntry, 0)
	for i := len(s.audit) - 1; i >= 0; i-- {
		if roomID != "" && s.audit[i].RoomID != roomID {
			continue
		}
		out = append(out, cloneAudit(s.audit[i]))
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out, nil
}

func (s *MemoryRunStore) UpsertPolicy(_ context.Context, policy DelegationPolicy) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.policies[policyKey(policy.RoomID, policy.PlayerID)] = policy
	return nil
}

func (s *MemoryRunStore) GetPolicy(_ context.Context, roomID, playerID string) (DelegationPolicy, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	policy, ok := s.policies[policyKey(roomID, playerID)]
	if !ok {
		return DelegationPolicy{}, ErrRunNotFound
	}
	return policy, nil
}

func policyKey(roomID, playerID string) string {
	return strings.TrimSpace(roomID) + "/" + strings.TrimSpace(playerID)
}

func cloneRun(run Run) Run {
	data, err := json.Marshal(run)
	if err != nil {
		return run
	}
	var out Run
	if err := json.Unmarshal(data, &out); err != nil {
		return run
	}
	return out
}

func cloneAudit(entry AuditEntry) AuditEntry {
	data, err := json.Marshal(entry)
	if err != nil {
		return entry
	}
	var out AuditEntry
	if err := json.Unmarshal(data, &out); err != nil {
		return entry
	}
	return out
}
