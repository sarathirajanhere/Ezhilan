package allocator

import (
	"fmt"
	"sort"
	"sync"
)

// SkillLevel represents proficiency in a skill.
type SkillLevel int

const (
	SkillNone    SkillLevel = 0
	SkillBeginner SkillLevel = 1
	SkillIntermediate SkillLevel = 2
	SkillAdvanced SkillLevel = 3
	SkillExpert   SkillLevel = 4
)

// MemberSkill represents a member's skill and proficiency.
type MemberSkill struct {
	Skill   string    `json:"skill"`
	Level   SkillLevel `json:"level"`
	Years   float64   `json:"years_experience"`
}

// TeamMemberProfile represents a team member's profile for allocation purposes.
type TeamMemberProfile struct {
	ID          string       `json:"id"`
	Name        string       `json:"name"`
	EzhilanID   string       `json:"ezhilan_id"`
	Skills      []MemberSkill `json:"skills"`
	CurrentLoad int          `json:"current_load"`        // number of currently assigned modules
	MaxLoad     int          `json:"max_load"`            // maximum modules they can handle
	Availability float64     `json:"availability"`        // 0.0 to 1.0
	Status       string       `json:"status"`              // online, offline, busy, away
}

// ModuleRequirement represents what a module needs.
type ModuleRequirement struct {
	ModuleID       string   `json:"module_id"`
	ModuleName     string   `json:"module_name"`
	Type           string   `json:"module_type"`
	RequiredSkills []string `json:"required_skills"`
	Complexity     int      `json:"complexity"`          // 1-5
	EstimatedHours int      `json:"estimated_hours"`
	Dependencies   []string `json:"dependencies"`        // module_ids this depends on
	Dependents     []string `json:"dependents"`          // module_ids that depend on this
	Status         string   `json:"status"`
	AssignedTo     string   `json:"assigned_to"`         // empty if unassigned
}

// AllocationSuggestion is a suggested assignment of a module to a member.
type AllocationSuggestion struct {
	ModuleID       string    `json:"module_id"`
	ModuleName     string    `json:"module_name"`
	SuggestedMemberID string   `json:"suggested_member_id"`
	SuggestedMemberName string `json:"suggested_member_name"`
	Confidence     float64   `json:"confidence"`         // 0.0 to 1.0
	SkillMatch     float64   `json:"skill_match"`        // how well skills match (0-1)
	Availability   float64   `json:"availability"`       // member availability (0-1)
	LoadFactor     float64   `json:"load_factor"`        // current load vs max (0-1)
	Reasoning      string    `json:"reasoning"`          // human-readable explanation
	DependencyReady bool     `json:"dependency_ready"`   // are all dependencies completed?
	Priority       string    `json:"priority"`           // high, medium, low
}

// AllocationResult is the result of running the allocator.
type AllocationResult struct {
	Suggestions    []*AllocationSuggestion `json:"suggestions"`
	Unallocatable  []string                `json:"unallocatable"`      // module_ids that can't be allocated yet
	TotalModules   int                     `json:"total_modules"`
	AllocatedCount int                     `json:"allocated_count"`
	UnassignedCount int                    `json:"unassigned_count"`
}

// Allocator performs intelligent task allocation.
type Allocator struct {
	mu        sync.RWMutex
	members   map[string]*TeamMemberProfile  // member_id -> profile
	modules   map[string]*ModuleRequirement  // module_id -> requirement
	completed map[string]bool                // module_id -> completed status
	nextSuggestionID int
}

// NewAllocator creates a new task allocator.
func NewAllocator() *Allocator {
	return &Allocator{
		members:      make(map[string]*TeamMemberProfile),
		modules:      make(map[string]*ModuleRequirement),
		completed:    make(map[string]bool),
	}
}

// AddMember adds a team member profile.
func (a *Allocator) AddMember(member *TeamMemberProfile) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.members[member.ID] = member
}

// GetMember returns a member profile by ID.
func (a *Allocator) GetMember(memberID string) (*TeamMemberProfile, bool) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	member, ok := a.members[memberID]
	return member, ok
}

// GetAllMembers returns all member profiles.
func (a *Allocator) GetAllMembers() []*TeamMemberProfile {
	a.mu.RLock()
	defer a.mu.RUnlock()

	members := make([]*TeamMemberProfile, 0, len(a.members))
	for _, member := range a.members {
		members = append(members, member)
	}
	sort.Slice(members, func(i, j int) bool {
		return members[i].Name < members[j].Name
	})
	return members
}

// UpdateMemberLoad updates a member's current load.
func (a *Allocator) UpdateMemberLoad(memberID string, currentLoad int) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	member, ok := a.members[memberID]
	if !ok {
		return fmt.Errorf("member %s not found", memberID)
	}
	member.CurrentLoad = currentLoad
	return nil
}

// UpdateMemberAvailability updates a member's availability.
func (a *Allocator) UpdateMemberAvailability(memberID string, availability float64) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	member, ok := a.members[memberID]
	if !ok {
		return fmt.Errorf("member %s not found", memberID)
	}
	if availability < 0 || availability > 1 {
		return fmt.Errorf("availability must be between 0 and 1")
	}
	member.Availability = availability
	return nil
}

// AddModule adds a module requirement.
func (a *Allocator) AddModule(module *ModuleRequirement) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.modules[module.ModuleID] = module
}

// GetModule returns a module requirement by ID.
func (a *Allocator) GetModule(moduleID string) (*ModuleRequirement, bool) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	mod, ok := a.modules[moduleID]
	return mod, ok
}

// GetAllModules returns all module requirements.
func (a *Allocator) GetAllModules() []*ModuleRequirement {
	a.mu.RLock()
	defer a.mu.RUnlock()

	modules := make([]*ModuleRequirement, 0, len(a.modules))
	for _, mod := range a.modules {
		modules = append(modules, mod)
	}
	sort.Slice(modules, func(i, j int) bool {
		return modules[i].ModuleName < modules[j].ModuleName
	})
	return modules
}

// MarkModuleCompleted marks a module as completed (unblocks dependents).
func (a *Allocator) MarkModuleCompleted(moduleID string) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	if _, ok := a.modules[moduleID]; !ok {
		return fmt.Errorf("module %s not found", moduleID)
	}
	a.completed[moduleID] = true
	return nil
}

// IsModuleCompleted checks if a module is completed.
func (a *Allocator) IsModuleCompleted(moduleID string) bool {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.completed[moduleID]
}

// allocate generates allocation suggestions for all unassigned modules.
func (a *Allocator) Allocate() *AllocationResult {
	a.mu.Lock()
	defer a.mu.Unlock()

	result := &AllocationResult{}

	// Get unassigned modules
	var unassigned []*ModuleRequirement
	for _, mod := range a.modules {
		if mod.AssignedTo == "" && mod.Status != "completed" {
			unassigned = append(unassigned, mod)
		}
	}
	result.TotalModules = len(a.modules)
	result.UnassignedCount = len(unassigned)

	// Sort by complexity (higher first) and dependency readiness
	sort.Slice(unassigned, func(i, j int) bool {
		depReadyI := a.areDependenciesReady(unassigned[i])
		depReadyJ := a.areDependenciesReady(unassigned[j])
		if depReadyI != depReadyJ {
			return depReadyI // ready dependencies first
		}
		return unassigned[i].Complexity > unassigned[j].Complexity
	})

	for _, mod := range unassigned {
		// Skip modules with unmet dependencies
		if !a.areDependenciesReady(mod) {
			continue
		}
		suggestion := a.evaluateModule(mod)
		if suggestion == nil {
			result.Unallocatable = append(result.Unallocatable, mod.ModuleID)
			continue
		}
		result.Suggestions = append(result.Suggestions, suggestion)
		if suggestion.Confidence > 0.5 {
			result.AllocatedCount++
		}
	}

	// Sort suggestions by confidence (highest first)
	sort.Slice(result.Suggestions, func(i, j int) bool {
		return result.Suggestions[i].Confidence > result.Suggestions[j].Confidence
	})

	return result
}

// evaluateModule evaluates which member is best for a module.
func (a *Allocator) evaluateModule(mod *ModuleRequirement) *AllocationSuggestion {
	// Check if dependencies are ready
	depReady := a.areDependenciesReady(mod)

	var bestMember *TeamMemberProfile
	var bestScore float64
	var bestSkillMatch float64

	for _, member := range a.members {
		// Skip members at max load
		if member.CurrentLoad >= member.MaxLoad {
			continue
		}

		// Skip offline members
		if member.Status == "offline" {
			continue
		}

		skillMatch := a.calculateSkillMatch(member, mod.RequiredSkills)
		availability := member.Availability
		loadFactor := float64(member.CurrentLoad) / float64(member.MaxLoad)

		// Combined score: skill match (50%) + availability (30%) + load (20%)
		score := skillMatch*0.5 + availability*0.3 + (1.0-loadFactor)*0.2

		// Bonus if dependencies are ready
		if depReady {
			score += 0.1
		}

		// Penalty for high complexity if member is beginner-level
		if mod.Complexity >= 4 {
			hasAdvanced := false
			for _, skill := range member.Skills {
				for _, req := range mod.RequiredSkills {
					if skill.Skill == req && skill.Level >= SkillAdvanced {
						hasAdvanced = true
						break
					}
				}
				if hasAdvanced {
					break
				}
			}
			if !hasAdvanced {
				score *= 0.7 // reduce score for complex tasks without advanced skills
			}
		}

		if score > bestScore {
			bestMember = member
			bestScore = score
			bestSkillMatch = skillMatch
		}
	}

	if bestMember == nil {
		return nil // no suitable member
	}

	// Determine priority
	priority := "medium"
	if mod.Complexity >= 4 {
		priority = "high"
	} else if mod.Complexity <= 2 {
		priority = "low"
	}

	// Build reasoning
	reasoning := fmt.Sprintf("Skill match: %.0f%%. ", bestSkillMatch*100)
	if bestMember.Availability > 0.8 {
		reasoning += "High availability. "
	} else if bestMember.Availability > 0.5 {
		reasoning += "Moderate availability. "
	} else {
		reasoning += "Low availability. "
	}
	if !depReady {
		reasoning += "Warning: dependencies not yet completed. "
	}
	if bestMember.CurrentLoad >= bestMember.MaxLoad/2 {
		reasoning += "Moderate current workload. "
	}

	return &AllocationSuggestion{
		ModuleID:             mod.ModuleID,
		ModuleName:           mod.ModuleName,
		SuggestedMemberID:    bestMember.ID,
		SuggestedMemberName:  bestMember.Name,
		Confidence:           bestScore,
		SkillMatch:           bestSkillMatch,
		Availability:         bestMember.Availability,
		LoadFactor:           float64(bestMember.CurrentLoad) / float64(bestMember.MaxLoad),
		Reasoning:            reasoning,
		DependencyReady:      depReady,
		Priority:             priority,
	}
}

// calculateSkillMatch calculates how well a member's skills match required skills.
func (a *Allocator) calculateSkillMatch(member *TeamMemberProfile, required []string) float64 {
	if len(required) == 0 {
		return 0.5 // neutral if no requirements
	}

	matched := 0
	totalWeight := 0.0
	matchedWeight := 0.0

	for _, req := range required {
		totalWeight += 1.0
		found := false
		for _, ms := range member.Skills {
			if ms.Skill == req {
				found = true
				matchedWeight += float64(ms.Level) / 4.0 // normalize to 0-1
				break
			}
		}
		if found {
			matched++
		}
	}

	if matched == 0 {
		return 0
	}

	// Base match ratio weighted by proficiency
	baseMatch := float64(matched) / float64(len(required))
	proficiencyBonus := matchedWeight / totalWeight

	return (baseMatch*0.6 + proficiencyBonus*0.4)
}

// areDependenciesReady checks if all dependencies of a module are completed.
func (a *Allocator) areDependenciesReady(mod *ModuleRequirement) bool {
	if len(mod.Dependencies) == 0 {
		return true
	}
	for _, depID := range mod.Dependencies {
		// Check completed map OR module status
		if a.completed[depID] {
			continue
		}
		if depMod, ok := a.modules[depID]; ok && depMod.Status == "completed" {
			continue
		}
		return false
	}
	return true
}

// GetDependencyReadyModules returns modules whose dependencies are all completed.
func (a *Allocator) GetDependencyReadyModules() []*ModuleRequirement {
	a.mu.RLock()
	defer a.mu.RUnlock()

	var result []*ModuleRequirement
	for _, mod := range a.modules {
		if mod.AssignedTo == "" && mod.Status != "completed" && a.areDependenciesReady(mod) {
			result = append(result, mod)
		}
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].Complexity > result[j].Complexity
	})
	return result
}

// GetBlockedModules returns modules blocked by incomplete dependencies.
func (a *Allocator) GetBlockedModules() []*ModuleRequirement {
	a.mu.RLock()
	defer a.mu.RUnlock()

	var result []*ModuleRequirement
	for _, mod := range a.modules {
		if mod.AssignedTo == "" && mod.Status != "completed" && !a.areDependenciesReady(mod) {
			result = append(result, mod)
		}
	}
	return result
}

// Stats returns allocator statistics.
type Stats struct {
	MemberCount       int `json:"member_count"`
	ModuleCount       int `json:"module_count"`
	UnassignedCount   int `json:"unassigned_count"`
	CompletedCount    int `json:"completed_count"`
	BlockedCount      int `json:"blocked_count"`
	ReadyCount        int `json:"ready_count"`
}

// Stats returns allocator statistics.
func (a *Allocator) Stats() Stats {
	a.mu.RLock()
	defer a.mu.RUnlock()

	stats := Stats{MemberCount: len(a.members), ModuleCount: len(a.modules)}
	for _, mod := range a.modules {
		if mod.AssignedTo == "" && mod.Status != "completed" {
			stats.UnassignedCount++
		}
		if mod.Status == "completed" {
			stats.CompletedCount++
		}
		if mod.AssignedTo == "" && mod.Status != "completed" && !a.areDependenciesReady(mod) {
			stats.BlockedCount++
		}
		if mod.AssignedTo == "" && mod.Status != "completed" && a.areDependenciesReady(mod) {
			stats.ReadyCount++
		}
	}
	return stats
}
