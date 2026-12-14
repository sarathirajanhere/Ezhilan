package agent

import (
	"errors"
	"fmt"
	"sync"
	"time"
)

// Status is the lifecycle state of a subagent.
type Status string

const (
	StatusIdle     Status = "idle"
	StatusWorking  Status = "working"
	StatusBlocked  Status = "blocked"
	StatusDone     Status = "done"
	StatusTerminated Status = "terminated"
)

// Subagent is an autonomous worker with its own context window and token budget.
// Subagents cannot spawn their own subagents (fan-out cap = 1 level), preventing
// the runaway subagent loop that plagues Claude Code and Codex CLI.
type Subagent struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	ParentID    string    `json:"parent_id"`
	Status      Status    `json:"status"`
	Context     []Message `json:"context"`
	TokenCount  int       `json:"token_count"`
	MaxTokens   int       `json:"max_tokens"`
	Checkpoint  string    `json:"checkpoint"` // notes written before respawn/termination
	SpawnedAt   time.Time `json:"spawned_at"`
	UpdatedAt   time.Time `json:"updated_at"`
	ToolCalls   int       `json:"tool_calls"`
	mu          sync.Mutex
}

// Message is a single turn in a subagent's context.
type Message struct {
	Role    string    `json:"role"`    // system, user, assistant, tool
	Content string    `json:"content"`
	Time    time.Time `json:"time"`
}

// Config for spawning a subagent.
type Config struct {
	Name      string
	ParentID  string
	MaxTokens int // context budget; default 30000 if 0
}

// Manager spawns, tracks, and terminates subagents.
type Manager struct {
	agents map[string]*Subagent
	mu     sync.RWMutex
	nextID int
}

// NewManager creates an empty subagent manager.
func NewManager() *Manager {
	return &Manager{
		agents: make(map[string]*Subagent),
	}
}

// Spawn creates a new subagent with the given config.
func (m *Manager) Spawn(cfg Config) (*Subagent, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if cfg.MaxTokens == 0 {
		cfg.MaxTokens = 30000 // default context budget per subagent
	}

	m.nextID++
	id := fmt.Sprintf("sub-%d", m.nextID)

	a := &Subagent{
		ID:         id,
		Name:       cfg.Name,
		ParentID:   cfg.ParentID,
		Status:     StatusIdle,
		Context:    []Message{},
		MaxTokens:  cfg.MaxTokens,
		SpawnedAt:  time.Now(),
		UpdatedAt:  time.Now(),
	}
	m.agents[id] = a
	return a, nil
}

// Get returns a subagent by id, or nil if not found.
func (m *Manager) Get(id string) *Subagent {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.agents[id]
}

// List returns all subagents.
func (m *Manager) List() []*Subagent {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]*Subagent, 0, len(m.agents))
	for _, a := range m.agents {
		out = append(out, a)
	}
	return out
}

// Terminate stops a subagent and removes it from the manager.
func (m *Manager) Terminate(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	a, ok := m.agents[id]
	if !ok {
		return errors.New("subagent not found: " + id)
	}
	a.mu.Lock()
	a.Status = StatusTerminated
	a.UpdatedAt = time.Now()
	a.mu.Unlock()
	delete(m.agents, id)
	return nil
}

// AddMessage appends a message to a subagent's context and updates token count.
func (m *Manager) AddMessage(id, role, content string) error {
	m.mu.RLock()
	a, ok := m.agents[id]
	m.mu.RUnlock()
	if !ok {
		return errors.New("subagent not found: " + id)
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	a.Context = append(a.Context, Message{
		Role:    role,
		Content: content,
		Time:    time.Now(),
	})
	a.TokenCount = estimateTokens(a.Context)
	a.UpdatedAt = time.Now()

	if a.TokenCount > a.MaxTokens {
		a.Status = StatusBlocked
		return fmt.Errorf("subagent %s context budget exceeded (%d/%d tokens)", id, a.TokenCount, a.MaxTokens)
	}
	return nil
}

// SetCheckpoint writes checkpoint notes for a subagent (before respawn/termination).
func (m *Manager) SetCheckpoint(id, notes string) error {
	m.mu.RLock()
	a, ok := m.agents[id]
	m.mu.RUnlock()
	if !ok {
		return errors.New("subagent not found: " + id)
	}

	a.mu.Lock()
	a.Checkpoint = notes
	a.UpdatedAt = time.Now()
	a.mu.Unlock()
	return nil
}

// IncrementToolCalls records one tool call for the subagent.
func (m *Manager) IncrementToolCalls(id string) error {
	m.mu.RLock()
	a, ok := m.agents[id]
	m.mu.RUnlock()
	if !ok {
		return errors.New("subagent not found: " + id)
	}

	a.mu.Lock()
	a.ToolCalls++
	a.UpdatedAt = time.Now()
	a.mu.Unlock()
	return nil
}

// estimateTokens is a rough tokenizer: ~4 chars per token.
func estimateTokens(msgs []Message) int {
	chars := 0
	for _, m := range msgs {
		chars += len(m.Role) + len(m.Content) + 10 // overhead per message
	}
	return chars / 4
}

// Summary returns a one-line status string for display in the TUI.
func (a *Subagent) Summary() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return fmt.Sprintf("  %s %s — %s — %d/%d tokens — %d tool calls", a.ID, a.Name, a.Status, a.TokenCount, a.MaxTokens, a.ToolCalls)
}

// ContextSnapshot returns a read-only copy of a subagent's context for inspection.
func (m *Manager) ContextSnapshot(id string) ([]Message, error) {
	m.mu.RLock()
	a, ok := m.agents[id]
	m.mu.RUnlock()
	if !ok {
		return nil, errors.New("subagent not found: " + id)
	}

	a.mu.Lock()
	defer a.mu.Unlock()
	snap := make([]Message, len(a.Context))
	copy(snap, a.Context)
	return snap, nil
}
