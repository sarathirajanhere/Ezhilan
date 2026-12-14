package coordinator

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// IntegrationPhase defines the current phase of the integration process.
type IntegrationPhase string

const (
	PhasePlanning   IntegrationPhase = "planning"
	PhaseDevelopment IntegrationPhase = "development"
	PhaseIntegration  IntegrationPhase = "integration"
	PhaseVerification IntegrationPhase = "verification"
	PhaseComplete     IntegrationPhase = "complete"
)

// ModuleIntegrationStatus tracks the integration status of a module.
type ModuleIntegrationStatus struct {
	ModuleID          string            `json:"module_id"`
	ModuleName        string            `json:"module_name"`
	Status            string            `json:"status"`              // not_started, in_progress, completed, blocked, integrated
	IntegrationStatus string            `json:"integration_status"` // not_integrated, partially_integrated, fully_integrated
	Dependencies      []string          `json:"dependencies"`
	Dependents        []string          `json:"dependents"`
	LastUpdated       time.Time         `json:"last_updated"`
	IntegrationNotes  string            `json:"integration_notes,omitempty"`
}

// ProjectIntegrationState tracks the overall integration state of a project.
type ProjectIntegrationState struct {
	ProjectID         string                   `json:"project_id"`
	ProjectName       string                   `json:"project_name"`
	Phase             IntegrationPhase         `json:"phase"`
	Modules           map[string]*ModuleIntegrationStatus `json:"modules"`
	OverallProgress   float64                  `json:"overall_progress"`    // 0.0 to 1.0
	ActiveConflicts   int                      `json:"active_conflicts"`
	ResolvedConflicts int                      `json:"resolved_conflicts"`
	PendingTasks      int                      `json:"pending_tasks"`
	CompletedTasks    int                      `json:"completed_tasks"`
	LastUpdated       time.Time                `json:"last_updated"`
}

// IntegrationEvent represents an event in the integration lifecycle.
type IntegrationEvent struct {
	ID          string    `json:"id"`
	ProjectID   string    `json:"project_id"`
	Type        string    `json:"type"`              // module_started, module_completed, conflict_detected, conflict_resolved, task_approved, task_completed, phase_changed
	ModuleID    string    `json:"module_id,omitempty"`
	TaskID      string    `json:"task_id,omitempty"`
	ConflictID  string    `json:"conflict_id,omitempty"`
	Description string    `json:"description"`
	Timestamp   time.Time `json:"timestamp"`
	ActorID     string    `json:"actor_id,omitempty"` // ezhilan_id or human_id who triggered the event
}

// Coordinator is the central integration agent that monitors all modules and manages final integration.
type Coordinator struct {
	mu            sync.RWMutex
	projectState  *ProjectIntegrationState
	events        []*IntegrationEvent
	dir           string
	nextEventID   int
}

// NewCoordinator creates a new central integration agent.
func NewCoordinator(dir string) *Coordinator {
	return &Coordinator{
		projectState: &ProjectIntegrationState{
			Modules:  make(map[string]*ModuleIntegrationStatus),
		},
		events:    make([]*IntegrationEvent, 0),
		dir:       dir,
	}
}

// Load loads coordinator state from disk.
func (c *Coordinator) Load() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	statePath := filepath.Join(c.dir, "integration_state.json")
	eventsPath := filepath.Join(c.dir, "integration_events.json")

	if _, err := os.Stat(statePath); os.IsNotExist(err) {
		return nil
	}

	data, err := os.ReadFile(statePath)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, c.projectState); err != nil {
		return err
	}

	if _, err := os.Stat(eventsPath); os.IsNotExist(err) {
		return nil
	}

	data, err = os.ReadFile(eventsPath)
	if err != nil {
		return err
	}
	var events []*IntegrationEvent
	if err := json.Unmarshal(data, &events); err == nil {
		for _, e := range events {
			c.events = append(c.events, e)
			if e.ID > fmt.Sprintf("ie-%d", c.nextEventID) {
				var n int
				fmt.Sscanf(e.ID, "ie-%d", &n)
				if n >= c.nextEventID {
					c.nextEventID = n + 1
				}
			}
		}
	}

	return nil
}

// Save persists coordinator state to disk.
func (c *Coordinator) Save() error {
	c.mu.RLock()
	defer c.mu.RUnlock()

	if err := os.MkdirAll(c.dir, 0o755); err != nil {
		return err
	}

	data, err := json.MarshalIndent(c.projectState, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(c.dir, "integration_state.json"), data, 0o644); err != nil {
		return err
	}

	data, err = json.MarshalIndent(c.events, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(c.dir, "integration_events.json"), data, 0o644)
}

// InitializeProject initializes the integration state for a project.
func (c *Coordinator) InitializeProject(projectID, projectName string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.projectState.ProjectID = projectID
	c.projectState.ProjectName = projectName
	c.projectState.Phase = PhasePlanning
	c.projectState.Modules = make(map[string]*ModuleIntegrationStatus)
	c.projectState.OverallProgress = 0
	c.projectState.LastUpdated = time.Now()

	c.addEventLocked(projectID, "", "", "", "project_initialized", "Project integration initialized", "")

	return nil
}

// AddModuleToIntegration adds a module to the integration tracking.
func (c *Coordinator) AddModuleToIntegration(moduleID, moduleName string, dependencies []string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if _, exists := c.projectState.Modules[moduleID]; exists {
		return fmt.Errorf("module %s already in integration tracking", moduleID)
	}

	c.projectState.Modules[moduleID] = &ModuleIntegrationStatus{
		ModuleID:          moduleID,
		ModuleName:        moduleName,
		Status:            "not_started",
		IntegrationStatus: "not_integrated",
		Dependencies:      dependencies,
		LastUpdated:       time.Now(),
	}
	c.projectState.LastUpdated = time.Now()
	c.recalculateProgressLocked()

	c.addEventLocked(c.projectState.ProjectID, moduleID, "", "", "module_added", fmt.Sprintf("Module %s added to integration tracking", moduleName), "")

	return nil
}

// UpdateModuleStatus updates the status of a module.
func (c *Coordinator) UpdateModuleStatus(moduleID, status string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	mod, ok := c.projectState.Modules[moduleID]
	if !ok {
		return fmt.Errorf("module %s not found", moduleID)
	}

	mod.Status = status
	mod.LastUpdated = time.Now()
	c.projectState.LastUpdated = time.Now()
	c.recalculateProgressLocked()

	c.addEventLocked(c.projectState.ProjectID, moduleID, "", "", "module_status_changed", fmt.Sprintf("Module %s status changed to %s", mod.ModuleName, status), "")

	return nil
}

// UpdateIntegrationStatus updates the integration status of a module.
func (c *Coordinator) UpdateIntegrationStatus(moduleID, integrationStatus string, notes string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	mod, ok := c.projectState.Modules[moduleID]
	if !ok {
		return fmt.Errorf("module %s not found", moduleID)
	}

	mod.IntegrationStatus = integrationStatus
	mod.IntegrationNotes = notes
	mod.LastUpdated = time.Now()
	c.projectState.LastUpdated = time.Now()
	c.recalculateProgressLocked()

	c.addEventLocked(c.projectState.ProjectID, moduleID, "", "", "module_integration_updated", fmt.Sprintf("Module %s integration status changed to %s", mod.ModuleName, integrationStatus), "")

	return nil
}

// ModuleStarted marks a module as started.
func (c *Coordinator) ModuleStarted(moduleID string) error {
	return c.UpdateModuleStatus(moduleID, "in_progress")
}

// ModuleCompleted marks a module as completed.
func (c *Coordinator) ModuleCompleted(moduleID string) error {
	return c.UpdateModuleStatus(moduleID, "completed")
}

// ModuleBlocked marks a module as blocked.
func (c *Coordinator) ModuleBlocked(moduleID string) error {
	return c.UpdateModuleStatus(moduleID, "blocked")
}

// RegisterConflict registers a conflict in the integration state.
func (c *Coordinator) RegisterConflict(conflictID string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.projectState.ActiveConflicts++
	c.projectState.LastUpdated = time.Now()

	c.addEventLocked(c.projectState.ProjectID, "", conflictID, "", "conflict_detected", fmt.Sprintf("Conflict %s detected", conflictID), "")

	return nil
}

// ResolveConflict registers a resolved conflict.
func (c *Coordinator) ResolveConflict(conflictID string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.projectState.ActiveConflicts > 0 {
		c.projectState.ActiveConflicts--
	}
	c.projectState.ResolvedConflicts++
	c.projectState.LastUpdated = time.Now()

	c.addEventLocked(c.projectState.ProjectID, "", conflictID, "", "conflict_resolved", fmt.Sprintf("Conflict %s resolved", conflictID), "")

	return nil
}

// TaskApproved registers that a task was approved.
func (c *Coordinator) TaskApproved(taskID string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.projectState.LastUpdated = time.Now()

	c.addEventLocked(c.projectState.ProjectID, "", "", taskID, "task_approved", fmt.Sprintf("Task %s approved", taskID), "")

	return nil
}

// TaskCompleted registers that a task was completed.
func (c *Coordinator) TaskCompleted(taskID string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.projectState.CompletedTasks++
	c.projectState.LastUpdated = time.Now()

	c.addEventLocked(c.projectState.ProjectID, "", "", taskID, "task_completed", fmt.Sprintf("Task %s completed", taskID), "")

	return nil
}

// AdvancePhase advances the integration phase.
func (c *Coordinator) AdvancePhase(newPhase IntegrationPhase) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	oldPhase := c.projectState.Phase
	c.projectState.Phase = newPhase
	c.projectState.LastUpdated = time.Now()

	c.addEventLocked(c.projectState.ProjectID, "", "", "", "phase_changed", fmt.Sprintf("Phase changed from %s to %s", oldPhase, newPhase), "")

	return nil
}

// GetProjectState returns the current project integration state.
func (c *Coordinator) GetProjectState() *ProjectIntegrationState {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.projectState
}

// GetModuleStatus returns the integration status of a module.
func (c *Coordinator) GetModuleStatus(moduleID string) (*ModuleIntegrationStatus, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	mod, ok := c.projectState.Modules[moduleID]
	return mod, ok
}

// GetAllModuleStatuses returns all module integration statuses.
func (c *Coordinator) GetAllModuleStatuses() []*ModuleIntegrationStatus {
	c.mu.RLock()
	defer c.mu.RUnlock()

	statuses := make([]*ModuleIntegrationStatus, 0, len(c.projectState.Modules))
	for _, mod := range c.projectState.Modules {
		statuses = append(statuses, mod)
	}
	sort.Slice(statuses, func(i, j int) bool {
		return statuses[i].ModuleName < statuses[j].ModuleName
	})
	return statuses
}

// GetEvents returns all integration events.
func (c *Coordinator) GetEvents() []*IntegrationEvent {
	c.mu.RLock()
	defer c.mu.RUnlock()

	events := make([]*IntegrationEvent, len(c.events))
	copy(events, c.events)
	sort.Slice(events, func(i, j int) bool {
		return events[i].Timestamp.After(events[j].Timestamp)
	})
	return events
}

// GetRecentEvents returns the most recent integration events.
func (c *Coordinator) GetRecentEvents(limit int) []*IntegrationEvent {
	c.mu.RLock()
	defer c.mu.RUnlock()

	events := make([]*IntegrationEvent, len(c.events))
	copy(events, c.events)
	sort.Slice(events, func(i, j int) bool {
		return events[i].Timestamp.After(events[j].Timestamp)
	})

	if limit > 0 && limit < len(events) {
		events = events[:limit]
	}
	return events
}

// IsIntegrationComplete checks if all modules are fully integrated.
func (c *Coordinator) IsIntegrationComplete() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()

	if c.projectState.Phase != PhaseComplete {
		return false
	}
	for _, mod := range c.projectState.Modules {
		if mod.IntegrationStatus != "fully_integrated" {
			return false
		}
	}
	return true
}

// GetBlockedModules returns modules that are blocked.
func (c *Coordinator) GetBlockedModules() []*ModuleIntegrationStatus {
	c.mu.RLock()
	defer c.mu.RUnlock()

	var result []*ModuleIntegrationStatus
	for _, mod := range c.projectState.Modules {
		if mod.Status == "blocked" {
			result = append(result, mod)
		}
	}
	return result
}

// GetModulesNotStarted returns modules that haven't started.
func (c *Coordinator) GetModulesNotStarted() []*ModuleIntegrationStatus {
	c.mu.RLock()
	defer c.mu.RUnlock()

	var result []*ModuleIntegrationStatus
	for _, mod := range c.projectState.Modules {
		if mod.Status == "not_started" {
			result = append(result, mod)
		}
	}
	return result
}

// addEventLocked adds an integration event (caller holds lock).
func (c *Coordinator) addEventLocked(projectID, moduleID, conflictID, taskID, eventType, description, actorID string) {
	c.nextEventID++
	event := &IntegrationEvent{
		ID:          fmt.Sprintf("ie-%d", c.nextEventID),
		ProjectID:   projectID,
		Type:        eventType,
		ModuleID:    moduleID,
		TaskID:      taskID,
		ConflictID:  conflictID,
		Description: description,
		Timestamp:   time.Now(),
		ActorID:     actorID,
	}
	c.events = append(c.events, event)
}

// recalculateProgressLocked recalculates overall progress (caller holds lock).
func (c *Coordinator) recalculateProgressLocked() {
	total := len(c.projectState.Modules)
	if total == 0 {
		c.projectState.OverallProgress = 0
		return
	}

	completed := 0
	for _, mod := range c.projectState.Modules {
		if mod.Status == "completed" || mod.IntegrationStatus == "fully_integrated" {
			completed++
		}
	}
	c.projectState.OverallProgress = float64(completed) / float64(total)
}

// Stats returns coordinator statistics.
type Stats struct {
	ProjectID         string         `json:"project_id"`
	Phase             string         `json:"phase"`
	OverallProgress   float64        `json:"overall_progress"`
	ModuleCount       int            `json:"module_count"`
	CompletedModules  int            `json:"completed_modules"`
	IntegratedModules int            `json:"integrated_modules"`
	BlockedModules    int            `json:"blocked_modules"`
	ActiveConflicts   int            `json:"active_conflicts"`
	ResolvedConflicts int            `json:"resolved_conflicts"`
	EventCount        int            `json:"event_count"`
}

// Stats returns coordinator statistics.
func (c *Coordinator) Stats() Stats {
	c.mu.RLock()
	defer c.mu.RUnlock()

	stats := Stats{
		ProjectID:      c.projectState.ProjectID,
		Phase:          string(c.projectState.Phase),
		OverallProgress: c.projectState.OverallProgress,
		ModuleCount:    len(c.projectState.Modules),
		EventCount:     len(c.events),
	}

	for _, mod := range c.projectState.Modules {
		if mod.Status == "completed" {
			stats.CompletedModules++
		}
		if mod.IntegrationStatus == "fully_integrated" {
			stats.IntegratedModules++
		}
		if mod.Status == "blocked" {
			stats.BlockedModules++
		}
	}
	stats.ActiveConflicts = c.projectState.ActiveConflicts
	stats.ResolvedConflicts = c.projectState.ResolvedConflicts

	return stats
}
