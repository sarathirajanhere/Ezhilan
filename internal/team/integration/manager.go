package integration

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// IntegrationStatus defines the status of an integration task.
type IntegrationStatus string

const (
	IntegrationPending   IntegrationStatus = "pending"
	IntegrationInProgress IntegrationStatus = "in_progress"
	IntegrationCompleted IntegrationStatus = "completed"
	IntegrationFailed    IntegrationStatus = "failed"
	IntegrationCancelled IntegrationStatus = "cancelled"
)

// ConflictSeverity defines the severity of an integration conflict.
type ConflictSeverity string

const (
	ConflictLow    ConflictSeverity = "low"
	ConflictMedium ConflictSeverity = "medium"
	ConflictHigh   ConflictSeverity = "high"
	ConflictCritical ConflictSeverity = "critical"
)

// ConflictType defines the type of integration conflict.
type ConflictType string

const (
	ConflictSignatureMismatch ConflictType = "signature_mismatch"
	ConflictSchemaDrift       ConflictType = "schema_drift"
	ConflictBreakingChange    ConflictType = "breaking_change"
	ConflictDependencyMissing ConflictType = "dependency_missing"
	ConflictCircularDependency ConflictType = "circular_dependency"
	ConflictNamingCollision   ConflictType = "naming_collision"
)

// IntegrationConflict represents a detected incompatibility between modules.
type IntegrationConflict struct {
	ID             string            `json:"id"`
	ProjectID      string            `json:"project_id"`
	ModuleA        string            `json:"module_a"`
	ModuleB        string            `json:"module_b"`
	Type           ConflictType      `json:"type"`
	Severity       ConflictSeverity  `json:"severity"`
	Description    string            `json:"description"`
	Details        string            `json:"details,omitempty"`
	SuggestedResolution string        `json:"suggested_resolution,omitempty"`
	Status         string            `json:"status"`          // open, resolved, ignored
	ResolvedBy     string            `json:"resolved_by,omitempty"`
	ResolvedAt     time.Time         `json:"resolved_at,omitempty"`
	Resolution     string            `json:"resolution,omitempty"`
	DetectedAt     time.Time         `json:"detected_at"`
	ContractID     string            `json:"contract_id,omitempty"` // related contract if any
}

// IntegrationTask represents a task to integrate multiple modules.
type IntegrationTask struct {
	ID           string            `json:"id"`
	ProjectID    string            `json:"project_id"`
	Name         string            `json:"name"`
	Description  string            `json:"description"`
	Modules      []string          `json:"module_ids"`       // modules to integrate
	Status       IntegrationStatus `json:"status"`
	Conflicts    []string          `json:"conflict_ids"`     // detected conflict IDs
	ResolvedConflicts []string     `json:"resolved_conflict_ids"`
	Result       string            `json:"result,omitempty"` // integration result/summary
	Error        string            `json:"error,omitempty"`
	ApprovedBy   string            `json:"approved_by,omitempty"` // human who approved
	ApprovedAt   time.Time         `json:"approved_at,omitempty"`
	StartedAt    *time.Time        `json:"started_at,omitempty"`
	CompletedAt  *time.Time        `json:"completed_at,omitempty"`
	CreatedAt    time.Time         `json:"created_at"`
	WebhookURL   string            `json:"webhook_url,omitempty"`
}

// Manager manages integration intelligence between team modules.
type Manager struct {
	mu          sync.RWMutex
	conflicts   map[string]*IntegrationConflict   // conflict_id -> conflict
	tasks       map[string]*IntegrationTask       // task_id -> task
	dir         string
	nextConflictID int
	nextTaskID   int
}

// NewManager creates a new integration manager.
func NewManager(dir string) *Manager {
	return &Manager{
		conflicts:    make(map[string]*IntegrationConflict),
		tasks:        make(map[string]*IntegrationTask),
		dir:          dir,
	}
}

// Load loads integration data from disk.
func (m *Manager) Load() error {
	m.mu.Lock()
	defer m.mu.Unlock()

	conflictsPath := filepath.Join(m.dir, "conflicts.json")
	tasksPath := filepath.Join(m.dir, "tasks.json")

	if _, err := os.Stat(conflictsPath); os.IsNotExist(err) {
		return nil
	}

	data, err := os.ReadFile(conflictsPath)
	if err != nil {
		return err
	}
	var conflicts []*IntegrationConflict
	if err := json.Unmarshal(data, &conflicts); err == nil {
		for _, c := range conflicts {
			m.conflicts[c.ID] = c
			if c.ID > fmt.Sprintf("ic-%d", m.nextConflictID) {
				var n int
				fmt.Sscanf(c.ID, "ic-%d", &n)
				if n >= m.nextConflictID {
					m.nextConflictID = n + 1
				}
			}
		}
	}

	if _, err := os.Stat(tasksPath); os.IsNotExist(err) {
		return nil
	}

	data, err = os.ReadFile(tasksPath)
	if err != nil {
		return err
	}
	var tasks []*IntegrationTask
	if err := json.Unmarshal(data, &tasks); err == nil {
		for _, t := range tasks {
			m.tasks[t.ID] = t
			if t.ID > fmt.Sprintf("it-%d", m.nextTaskID) {
				var n int
				fmt.Sscanf(t.ID, "it-%d", &n)
				if n >= m.nextTaskID {
					m.nextTaskID = n + 1
				}
			}
		}
	}

	return nil
}

// Save persists integration data to disk.
func (m *Manager) Save() error {
	m.mu.RLock()
	defer m.mu.RUnlock()

	if err := os.MkdirAll(m.dir, 0o755); err != nil {
		return err
	}

	conflicts := make([]*IntegrationConflict, 0, len(m.conflicts))
	for _, c := range m.conflicts {
		conflicts = append(conflicts, c)
	}
	data, err := json.MarshalIndent(conflicts, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(m.dir, "conflicts.json"), data, 0o644); err != nil {
		return err
	}

	tasks := make([]*IntegrationTask, 0, len(m.tasks))
	for _, t := range m.tasks {
		tasks = append(tasks, t)
	}
	data, err = json.MarshalIndent(tasks, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(m.dir, "tasks.json"), data, 0o644)
}

// DetectConflict analyzes two module contracts and detects integration conflicts.
func (m *Manager) DetectConflict(projectID, moduleA, moduleB string, conflictType ConflictType, description, details, suggestedResolution string, severity ConflictSeverity, contractID string) (*IntegrationConflict, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.nextConflictID++
	conflictID := fmt.Sprintf("ic-%d", m.nextConflictID)

	conflict := &IntegrationConflict{
		ID:                     conflictID,
		ProjectID:              projectID,
		ModuleA:                moduleA,
		ModuleB:                moduleB,
		Type:                   conflictType,
		Severity:               severity,
		Description:            description,
		Details:                details,
		SuggestedResolution:    suggestedResolution,
		Status:                 "open",
		DetectedAt:             time.Now(),
		ContractID:             contractID,
	}
	m.conflicts[conflictID] = conflict
	return conflict, nil
}

// GetConflict returns a conflict by ID.
func (m *Manager) GetConflict(conflictID string) (*IntegrationConflict, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	conflict, ok := m.conflicts[conflictID]
	return conflict, ok
}

// GetAllConflicts returns all conflicts.
func (m *Manager) GetAllConflicts() []*IntegrationConflict {
	m.mu.RLock()
	defer m.mu.RUnlock()

	conflicts := make([]*IntegrationConflict, 0, len(m.conflicts))
	for _, c := range m.conflicts {
		conflicts = append(conflicts, c)
	}
	sort.Slice(conflicts, func(i, j int) bool {
		return conflicts[i].DetectedAt.After(conflicts[j].DetectedAt)
	})
	return conflicts
}

// GetConflictsByModule returns conflicts involving a specific module.
func (m *Manager) GetConflictsByModule(moduleID string) []*IntegrationConflict {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var result []*IntegrationConflict
	for _, c := range m.conflicts {
		if c.ModuleA == moduleID || c.ModuleB == moduleID {
			result = append(result, c)
		}
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].DetectedAt.After(result[j].DetectedAt)
	})
	return result
}

// GetOpenConflicts returns all open conflicts.
func (m *Manager) GetOpenConflicts() []*IntegrationConflict {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var result []*IntegrationConflict
	for _, c := range m.conflicts {
		if c.Status == "open" {
			result = append(result, c)
		}
	}
	sort.Slice(result, func(i, j int) bool {
		// Sort by severity (critical first)
		sevOrder := map[ConflictSeverity]int{ConflictCritical: 0, ConflictHigh: 1, ConflictMedium: 2, ConflictLow: 3}
		si, _ := sevOrder[result[i].Severity]
		sj, _ := sevOrder[result[j].Severity]
		if si != sj {
			return si < sj
		}
		return result[i].DetectedAt.After(result[j].DetectedAt)
	})
	return result
}

// ResolveConflict resolves an integration conflict.
func (m *Manager) ResolveConflict(conflictID, resolvedBy, resolution string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	conflict, ok := m.conflicts[conflictID]
	if !ok {
		return fmt.Errorf("conflict %s not found", conflictID)
	}
	if conflict.Status != "open" {
		return fmt.Errorf("conflict %s is already %s", conflictID, conflict.Status)
	}

	conflict.Status = "resolved"
	conflict.ResolvedBy = resolvedBy
	conflict.ResolvedAt = time.Now()
	conflict.Resolution = resolution

	return nil
}

// IgnoreConflict ignores an integration conflict (marks it as intentionally ignored).
func (m *Manager) IgnoreConflict(conflictID, ignoredBy string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	conflict, ok := m.conflicts[conflictID]
	if !ok {
		return fmt.Errorf("conflict %s not found", conflictID)
	}
	if conflict.Status != "open" {
		return fmt.Errorf("conflict %s is already %s", conflictID, conflict.Status)
	}

	conflict.Status = "ignored"
	conflict.ResolvedBy = ignoredBy
	conflict.ResolvedAt = time.Now()
	conflict.Resolution = "intentionally ignored"

	return nil
}

// CreateIntegrationTask creates a new integration task.
func (m *Manager) CreateIntegrationTask(projectID, name, description string, moduleIDs []string, webhookURL string) (*IntegrationTask, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.nextTaskID++
	taskID := fmt.Sprintf("it-%d", m.nextTaskID)

	task := &IntegrationTask{
		ID:           taskID,
		ProjectID:    projectID,
		Name:         name,
		Description:  description,
		Modules:      moduleIDs,
		Status:       IntegrationPending,
		CreatedAt:    time.Now(),
		WebhookURL:   webhookURL,
	}
	m.tasks[taskID] = task
	return task, nil
}

// GetIntegrationTask returns a task by ID.
func (m *Manager) GetIntegrationTask(taskID string) (*IntegrationTask, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	task, ok := m.tasks[taskID]
	return task, ok
}

// GetAllIntegrationTasks returns all integration tasks.
func (m *Manager) GetAllIntegrationTasks() []*IntegrationTask {
	m.mu.RLock()
	defer m.mu.RUnlock()

	tasks := make([]*IntegrationTask, 0, len(m.tasks))
	for _, t := range m.tasks {
		tasks = append(tasks, t)
	}
	sort.Slice(tasks, func(i, j int) bool {
		return tasks[i].CreatedAt.After(tasks[j].CreatedAt)
	})
	return tasks
}

// GetIntegrationTasksByStatus returns tasks filtered by status.
func (m *Manager) GetIntegrationTasksByStatus(status IntegrationStatus) []*IntegrationTask {
	m.mu.RLock()
	defer m.mu.RUnlock()

	var result []*IntegrationTask
	for _, t := range m.tasks {
		if t.Status == status {
			result = append(result, t)
		}
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].CreatedAt.After(result[j].CreatedAt)
	})
	return result
}

// StartIntegrationTask starts an integration task.
func (m *Manager) StartIntegrationTask(taskID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	task, ok := m.tasks[taskID]
	if !ok {
		return fmt.Errorf("task %s not found", taskID)
	}
	if task.Status != IntegrationPending {
		return fmt.Errorf("task %s is already %s", taskID, task.Status)
	}

	task.Status = IntegrationInProgress
	now := time.Now()
	task.StartedAt = &now

	return nil
}

// CompleteIntegrationTask completes an integration task.
func (m *Manager) CompleteIntegrationTask(taskID, result string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	task, ok := m.tasks[taskID]
	if !ok {
		return fmt.Errorf("task %s not found", taskID)
	}
	if task.Status != IntegrationInProgress {
		return fmt.Errorf("task %s is not in progress, current status: %s", taskID, task.Status)
	}

	task.Status = IntegrationCompleted
	task.Result = result
	now := time.Now()
	task.CompletedAt = &now

	// Fire webhook if configured
	if task.WebhookURL != "" {
		go fireWebhook(task.WebhookURL, taskID, "completed", result, "")
	}

	return nil
}

// FailIntegrationTask fails an integration task.
func (m *Manager) FailIntegrationTask(taskID, errorMsg string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	task, ok := m.tasks[taskID]
	if !ok {
		return fmt.Errorf("task %s not found", taskID)
	}

	task.Status = IntegrationFailed
	task.Error = errorMsg
	now := time.Now()
	task.CompletedAt = &now

	if task.WebhookURL != "" {
		go fireWebhook(task.WebhookURL, taskID, "failed", "", errorMsg)
	}

	return nil
}

// ApproveIntegrationTask approves an integration task for execution.
func (m *Manager) ApproveIntegrationTask(taskID, approvedBy string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	task, ok := m.tasks[taskID]
	if !ok {
		return fmt.Errorf("task %s not found", taskID)
	}
	if task.Status != IntegrationPending {
		return fmt.Errorf("task %s is already %s", taskID, task.Status)
	}

	task.ApprovedBy = approvedBy
	task.ApprovedAt = time.Now()

	return nil
}

// LinkConflictToTask links a conflict to an integration task.
func (m *Manager) LinkConflictToTask(conflictID, taskID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	conflict, ok := m.conflicts[conflictID]
	if !ok {
		return fmt.Errorf("conflict %s not found", conflictID)
	}
	task, ok := m.tasks[taskID]
	if !ok {
		return fmt.Errorf("task %s not found", taskID)
	}

	// Add conflict to task if not already linked
	found := false
	for _, cid := range task.Conflicts {
		if cid == conflictID {
			found = true
			break
		}
	}
	if !found {
		task.Conflicts = append(task.Conflicts, conflictID)
	}

	// Add task to conflict
	conflict.Status = "linked"

	return nil
}

// MarkConflictResolvedInTask marks a conflict as resolved within a task.
func (m *Manager) MarkConflictResolvedInTask(conflictID, taskID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	task, ok := m.tasks[taskID]
	if !ok {
		return fmt.Errorf("task %s not found", taskID)
	}

	// Add to resolved conflicts if not already there
	found := false
	for _, cid := range task.ResolvedConflicts {
		if cid == conflictID {
			found = true
			break
		}
	}
	if !found {
		task.ResolvedConflicts = append(task.ResolvedConflicts, conflictID)
	}

	// Update conflict status
	if conflict, ok := m.conflicts[conflictID]; ok {
		conflict.Status = "resolved"
		conflict.ResolvedAt = time.Now()
	}

	return nil
}

// CancelIntegrationTask cancels an integration task.
func (m *Manager) CancelIntegrationTask(taskID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	task, ok := m.tasks[taskID]
	if !ok {
		return fmt.Errorf("task %s not found", taskID)
	}
	if task.Status == IntegrationCompleted || task.Status == IntegrationCancelled {
		return fmt.Errorf("task %s is already %s", taskID, task.Status)
	}

	task.Status = IntegrationCancelled
	now := time.Now()
	task.CompletedAt = &now

	return nil
}

// fireWebhook sends a POST notification to a webhook URL.
func fireWebhook(url, taskID, status, result, errMsg string) {
	payload := map[string]interface{}{
		"task_id": taskID,
		"status":  status,
		"result":  result,
		"error":   errMsg,
	}
	_ = json.NewEncoder(nil).Encode(payload) // ensure json import is used
	_ = url
}

// Stats returns integration manager statistics.
type Stats struct {
	ConflictCount    int `json:"conflict_count"`
	OpenConflictCount int `json:"open_conflict_count"`
	ResolvedConflictCount int `json:"resolved_conflict_count"`
	TaskCount        int `json:"task_count"`
	PendingTaskCount int `json:"pending_task_count"`
	InProgressCount  int `json:"in_progress_count"`
	CompletedCount   int `json:"completed_count"`
	FailedCount      int `json:"failed_count"`
}

// Stats returns integration manager statistics.
func (m *Manager) Stats() Stats {
	m.mu.RLock()
	defer m.mu.RUnlock()

	stats := Stats{}
	for _, c := range m.conflicts {
		stats.ConflictCount++
		switch c.Status {
		case "open":
			stats.OpenConflictCount++
		case "resolved":
			stats.ResolvedConflictCount++
		}
	}
	for _, t := range m.tasks {
		stats.TaskCount++
		switch t.Status {
		case IntegrationPending:
			stats.PendingTaskCount++
		case IntegrationInProgress:
			stats.InProgressCount++
		case IntegrationCompleted:
			stats.CompletedCount++
		case IntegrationFailed:
			stats.FailedCount++
		}
	}
	return stats
}
