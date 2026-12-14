package blueprint

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// ModuleType defines the type of a module in the project.
type ModuleType string

const (
	ModuleTypeAPI      ModuleType = "api"
	ModuleTypeFrontend ModuleType = "frontend"
	ModuleTypeBackend  ModuleType = "backend"
	ModuleTypeDatabase ModuleType = "database"
	ModuleTypeWorker   ModuleType = "worker"
	ModuleTypeShared   ModuleType = "shared"
	ModuleTypeInfrastructure ModuleType = "infrastructure"
)

// ModuleStatus defines the status of a module.
type ModuleStatus string

const (
	ModuleUnassigned ModuleStatus = "unassigned"
	ModuleClaimed    ModuleStatus = "claimed"
	ModuleInProgress ModuleStatus = "in_progress"
	ModuleReview     ModuleStatus = "review"
	ModuleCompleted  ModuleStatus = "completed"
	ModuleBlocked    ModuleStatus = "blocked"
)

// BlueprintModule represents a module in the shared project blueprint.
type BlueprintModule struct {
	ID             string    `json:"id"`
	ProjectID      string    `json:"project_id"`
	Name           string    `json:"name"`
	Type           ModuleType `json:"type"`
	Description    string    `json:"description"`
	Path           string    `json:"path"`             // filesystem path within project
	Status         ModuleStatus `json:"status"`
	AssignedTo     string    `json:"assigned_to"`      // member_id or empty if unassigned
	AssignedToName string    `json:"assigned_to_name"`
	EzhilanID      string    `json:"ezhilan_id"`       // ezhilan instance working on it
	Dependencies   []string   `json:"dependencies"`     // module_ids this depends on
	Dependents     []string   `json:"dependents"`       // module_ids that depend on this
	Complexity     int        `json:"complexity"`       // 1-5 scale
	EstimatedHours int        `json:"estimated_hours"`
	RequiredSkills []string   `json:"required_skills"`
	ContractRefs   []string   `json:"contract_refs"`    // contract IDs this module implements
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

// ProjectBlueprint is the shared project specification.
type ProjectBlueprint struct {
	ID           string            `json:"id"`
	Name         string            `json:"name"`
	Description  string            `json:"description"`
	Architecture string            `json:"architecture"`     // high-level architecture description
	TechStack    []string          `json:"tech_stack"`       // languages, frameworks, tools
	Modules      map[string]*BlueprintModule `json:"modules"`
	Members      []string          `json:"members"`          // member_ids in this project
	OwnerID      string            `json:"owner_id"`         // member_id who created the project
	CreatedAt    time.Time         `json:"created_at"`
	UpdatedAt    time.Time         `json:"updated_at"`
}

// BlueprintChange represents a proposed change to the blueprint.
type BlueprintChange struct {
	ID          string    `json:"id"`
	ProjectID   string    `json:"project_id"`
	ProposedBy  string    `json:"proposed_by"`      // member_id
	ProposedByName string  `json:"proposed_by_name"`
	Type        string    `json:"type"`             // add_module, modify_module, remove_module, change_assignment
	TargetID    string    `json:"target_id"`        // module_id or empty
	Details     string    `json:"details"`          // human-readable description
	Status      string    `json:"status"`           // pending, approved, rejected
	ApprovedBy  string    `json:"approved_by,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	ResolvedAt  time.Time `json:"resolved_at,omitempty"`
}

// Manager manages the shared project blueprint.
type Manager struct {
	mu        sync.RWMutex
	blueprint *ProjectBlueprint
	changes   map[string]*BlueprintChange  // change_id -> change
	dir       string
	nextChangeID int
}

// NewManager creates a new blueprint manager.
func NewManager(dir string) *Manager {
	return &Manager{
		blueprint: &ProjectBlueprint{
			Modules:  make(map[string]*BlueprintModule),
			Members:  make([]string, 0),
		},
		changes:     make(map[string]*BlueprintChange),
		dir:         dir,
	}
}

// Load loads blueprint data from disk.
func (bm *Manager) Load() error {
	bm.mu.Lock()
	defer bm.mu.Unlock()

	bpPath := filepath.Join(bm.dir, "blueprint.json")
	changesPath := filepath.Join(bm.dir, "changes.json")

	if _, err := os.Stat(bpPath); os.IsNotExist(err) {
		return nil
	}

	data, err := os.ReadFile(bpPath)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, bm.blueprint); err != nil {
		return err
	}

	if _, err := os.Stat(changesPath); os.IsNotExist(err) {
		return nil
	}

	data, err = os.ReadFile(changesPath)
	if err != nil {
		return err
	}
	var changes []*BlueprintChange
	if err := json.Unmarshal(data, &changes); err == nil {
		for _, c := range changes {
			bm.changes[c.ID] = c
			if c.ID > fmt.Sprintf("bc-%d", bm.nextChangeID) {
				var n int
				fmt.Sscanf(c.ID, "bc-%d", &n)
				if n >= bm.nextChangeID {
					bm.nextChangeID = n + 1
				}
			}
		}
	}

	return nil
}

// Save persists blueprint data to disk.
func (bm *Manager) Save() error {
	bm.mu.RLock()
	defer bm.mu.RUnlock()

	if err := os.MkdirAll(bm.dir, 0o755); err != nil {
		return err
	}

	data, err := json.MarshalIndent(bm.blueprint, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(bm.dir, "blueprint.json"), data, 0o644); err != nil {
		return err
	}

	changes := make([]*BlueprintChange, 0, len(bm.changes))
	for _, c := range bm.changes {
		changes = append(changes, c)
	}
	data, err = json.MarshalIndent(changes, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(bm.dir, "changes.json"), data, 0o644)
}

// Initialize creates a new project blueprint.
func (bm *Manager) Initialize(projectID, name, description, architecture, ownerID string, techStack []string) error {
	bm.mu.Lock()
	defer bm.mu.Unlock()

	now := time.Now()
	bm.blueprint.ID = projectID
	bm.blueprint.Name = name
	bm.blueprint.Description = description
	bm.blueprint.Architecture = architecture
	bm.blueprint.TechStack = techStack
	bm.blueprint.OwnerID = ownerID
	bm.blueprint.Members = append(bm.blueprint.Members, ownerID)
	bm.blueprint.CreatedAt = now
	bm.blueprint.UpdatedAt = now

	return nil
}

// AddModule adds a new module to the blueprint.
func (bm *Manager) AddModule(module *BlueprintModule) error {
	bm.mu.Lock()
	defer bm.mu.Unlock()

	if module.ID == "" {
		return fmt.Errorf("module ID cannot be empty")
	}
	if _, exists := bm.blueprint.Modules[module.ID]; exists {
		return fmt.Errorf("module %s already exists", module.ID)
	}

	now := time.Now()
	module.CreatedAt = now
	module.UpdatedAt = now

	bm.blueprint.Modules[module.ID] = module
	bm.blueprint.UpdatedAt = now

	// Add dependent relationships
	for _, depID := range module.Dependencies {
		if dep, exists := bm.blueprint.Modules[depID]; exists {
			found := false
			for _, d := range dep.Dependents {
				if d == module.ID {
					found = true
					break
				}
			}
			if !found {
				dep.Dependents = append(dep.Dependents, module.ID)
				dep.UpdatedAt = now
			}
		}
	}

	return nil
}

// GetModule returns a module by ID.
func (bm *Manager) GetModule(moduleID string) (*BlueprintModule, bool) {
	bm.mu.RLock()
	defer bm.mu.RUnlock()
	mod, ok := bm.blueprint.Modules[moduleID]
	return mod, ok
}

// GetAllModules returns all modules.
func (bm *Manager) GetAllModules() []*BlueprintModule {
	bm.mu.RLock()
	defer bm.mu.RUnlock()

	modules := make([]*BlueprintModule, 0, len(bm.blueprint.Modules))
	for _, mod := range bm.blueprint.Modules {
		modules = append(modules, mod)
	}
	sort.Slice(modules, func(i, j int) bool {
		return modules[i].Name < modules[j].Name
	})
	return modules
}

// GetModulesByStatus returns modules filtered by status.
func (bm *Manager) GetModulesByStatus(status ModuleStatus) []*BlueprintModule {
	bm.mu.RLock()
	defer bm.mu.RUnlock()

	var result []*BlueprintModule
	for _, mod := range bm.blueprint.Modules {
		if mod.Status == status {
			result = append(result, mod)
		}
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].Name < result[j].Name
	})
	return result
}

// GetModulesByMember returns modules assigned to a member.
func (bm *Manager) GetModulesByMember(memberID string) []*BlueprintModule {
	bm.mu.RLock()
	defer bm.mu.RUnlock()

	var result []*BlueprintModule
	for _, mod := range bm.blueprint.Modules {
		if mod.AssignedTo == memberID {
			result = append(result, mod)
		}
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].Name < result[j].Name
	})
	return result
}

// AssignModule assigns a module to a member.
func (bm *Manager) AssignModule(moduleID, memberID, memberName, ezhilanID string) error {
	bm.mu.Lock()
	defer bm.mu.Unlock()

	mod, ok := bm.blueprint.Modules[moduleID]
	if !ok {
		return fmt.Errorf("module %s not found", moduleID)
	}

	mod.AssignedTo = memberID
	mod.AssignedToName = memberName
	mod.EzhilanID = ezhilanID
	mod.Status = ModuleClaimed
	mod.UpdatedAt = time.Now()
	bm.blueprint.UpdatedAt = time.Now()

	return nil
}

// UnassignModule removes assignment from a module.
func (bm *Manager) UnassignModule(moduleID string) error {
	bm.mu.Lock()
	defer bm.mu.Unlock()

	mod, ok := bm.blueprint.Modules[moduleID]
	if !ok {
		return fmt.Errorf("module %s not found", moduleID)
	}

	mod.AssignedTo = ""
	mod.AssignedToName = ""
	mod.EzhilanID = ""
	mod.Status = ModuleUnassigned
	mod.UpdatedAt = time.Now()
	bm.blueprint.UpdatedAt = time.Now()

	return nil
}

// UpdateModuleStatus updates the status of a module.
func (bm *Manager) UpdateModuleStatus(moduleID string, status ModuleStatus) error {
	bm.mu.Lock()
	defer bm.mu.Unlock()

	mod, ok := bm.blueprint.Modules[moduleID]
	if !ok {
		return fmt.Errorf("module %s not found", moduleID)
	}

	mod.Status = status
	mod.UpdatedAt = time.Now()
	bm.blueprint.UpdatedAt = time.Now()

	return nil
}

// UpdateModuleDetails updates module details (description, complexity, required skills, etc.).
func (bm *Manager) UpdateModuleDetails(moduleID, description string, complexity int, estimatedHours int, requiredSkills []string) error {
	bm.mu.Lock()
	defer bm.mu.Unlock()

	mod, ok := bm.blueprint.Modules[moduleID]
	if !ok {
		return fmt.Errorf("module %s not found", moduleID)
	}

	mod.Description = description
	mod.Complexity = complexity
	mod.EstimatedHours = estimatedHours
	mod.RequiredSkills = requiredSkills
	mod.UpdatedAt = time.Now()
	bm.blueprint.UpdatedAt = time.Now()

	return nil
}

// AddMemberToProject adds a member to the project.
func (bm *Manager) AddMemberToProject(memberID string) error {
	bm.mu.Lock()
	defer bm.mu.Unlock()

	for _, id := range bm.blueprint.Members {
		if id == memberID {
			return nil // already a member
		}
	}
	bm.blueprint.Members = append(bm.blueprint.Members, memberID)
	bm.blueprint.UpdatedAt = time.Now()

	return nil
}

// GetBlueprint returns the current blueprint.
func (bm *Manager) GetBlueprint() *ProjectBlueprint {
	bm.mu.RLock()
	defer bm.mu.RUnlock()
	return bm.blueprint
}

// ProposeChange creates a proposed blueprint change.
func (bm *Manager) ProposeChange(projectID, proposedBy, proposedByName, changeType, targetID, details string) (*BlueprintChange, error) {
	bm.mu.Lock()
	defer bm.mu.Unlock()

	bm.nextChangeID++
	change := &BlueprintChange{
		ID:             fmt.Sprintf("bc-%d", bm.nextChangeID),
		ProjectID:      projectID,
		ProposedBy:     proposedBy,
		ProposedByName: proposedByName,
		Type:           changeType,
		TargetID:       targetID,
		Details:        details,
		Status:         "pending",
		CreatedAt:      time.Now(),
	}
	bm.changes[change.ID] = change
	return change, nil
}

// ApproveChange approves a proposed blueprint change.
func (bm *Manager) ApproveChange(changeID, approvedBy string) error {
	bm.mu.Lock()
	defer bm.mu.Unlock()

	change, ok := bm.changes[changeID]
	if !ok {
		return fmt.Errorf("change %s not found", changeID)
	}
	if change.Status != "pending" {
		return fmt.Errorf("change %s is already %s", changeID, change.Status)
	}

	change.Status = "approved"
	change.ApprovedBy = approvedBy
	change.ResolvedAt = time.Now()

	// Apply the change to the blueprint
	return bm.applyApprovedChangeLocked(change)
}

// RejectChange rejects a proposed blueprint change.
func (bm *Manager) RejectChange(changeID, approvedBy string) error {
	bm.mu.Lock()
	defer bm.mu.Unlock()

	change, ok := bm.changes[changeID]
	if !ok {
		return fmt.Errorf("change %s not found", changeID)
	}
	if change.Status != "pending" {
		return fmt.Errorf("change %s is already %s", changeID, change.Status)
	}

	change.Status = "rejected"
	change.ApprovedBy = approvedBy
	change.ResolvedAt = time.Now()

	return nil
}

// applyApprovedChangeLocked applies an approved change to the blueprint (caller holds lock).
func (bm *Manager) applyApprovedChangeLocked(change *BlueprintChange) error {
	switch change.Type {
	case "add_module":
		// The module should already exist in the blueprint as unassigned; approval just confirms it
		bm.blueprint.UpdatedAt = time.Now()
	case "modify_module":
		if change.TargetID != "" {
			if mod, ok := bm.blueprint.Modules[change.TargetID]; ok {
				mod.UpdatedAt = time.Now()
			}
		}
	case "remove_module":
		if change.TargetID != "" {
			delete(bm.blueprint.Modules, change.TargetID)
			// Clean up dependents
			for _, mod := range bm.blueprint.Modules {
				filtered := make([]string, 0, len(mod.Dependents))
				for _, d := range mod.Dependents {
					if d != change.TargetID {
						filtered = append(filtered, d)
					}
				}
				mod.Dependents = filtered
			}
		}
	case "change_assignment":
		// Handled by AssignModule/UnassignModule directly; approval just confirms
		bm.blueprint.UpdatedAt = time.Now()
	}
	return nil
}

// GetChanges returns all blueprint changes.
func (bm *Manager) GetChanges() []*BlueprintChange {
	bm.mu.RLock()
	defer bm.mu.RUnlock()

	changes := make([]*BlueprintChange, 0, len(bm.changes))
	for _, c := range bm.changes {
		changes = append(changes, c)
	}
	sort.Slice(changes, func(i, j int) bool {
		return changes[i].CreatedAt.After(changes[j].CreatedAt)
	})
	return changes
}

// GetPendingChanges returns pending blueprint changes.
func (bm *Manager) GetPendingChanges() []*BlueprintChange {
	bm.mu.RLock()
	defer bm.mu.RUnlock()

	var result []*BlueprintChange
	for _, c := range bm.changes {
		if c.Status == "pending" {
			result = append(result, c)
		}
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].CreatedAt.After(result[j].CreatedAt)
	})
	return result
}

// GetProjectID returns the current project ID.
func (bm *Manager) GetProjectID() string {
	bm.mu.RLock()
	defer bm.mu.RUnlock()
	return bm.blueprint.ID
}

// GetProjectName returns the current project name.
func (bm *Manager) GetProjectName() string {
	bm.mu.RLock()
	defer bm.mu.RUnlock()
	return bm.blueprint.Name
}

// Stats returns blueprint statistics.
type Stats struct {
	ModuleCount     int `json:"module_count"`
	UnassignedCount int `json:"unassigned_count"`
	InProgressCount int `json:"in_progress_count"`
	CompletedCount  int `json:"completed_count"`
	BlockedCount    int `json:"blocked_count"`
	PendingChanges  int `json:"pending_changes"`
	MemberCount     int `json:"member_count"`
}

// Stats returns blueprint statistics.
func (bm *Manager) Stats() Stats {
	bm.mu.RLock()
	defer bm.mu.RUnlock()

	stats := Stats{MemberCount: len(bm.blueprint.Members)}
	for _, mod := range bm.blueprint.Modules {
		stats.ModuleCount++
		switch mod.Status {
		case ModuleUnassigned:
			stats.UnassignedCount++
		case ModuleInProgress:
			stats.InProgressCount++
		case ModuleCompleted:
			stats.CompletedCount++
		case ModuleBlocked:
			stats.BlockedCount++
		}
	}
	for _, c := range bm.changes {
		if c.Status == "pending" {
			stats.PendingChanges++
		}
	}
	return stats
}
