package skill

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// SkillType represents the category of a skill.
type SkillType string

const (
	SkillTypeWorkflow   SkillType = "workflow"   // multi-step procedure
	SkillTypePattern    SkillType = "pattern"    // code pattern
	SkillTypeCommand    SkillType = "command"    // shell command sequence
	SkillTypeToolUse    SkillType = "tool_use"   // tool combination
	SkillTypeDebugging  SkillType = "debugging"  // debug + fix pattern
)

// Skill represents a reusable, validated workflow extracted from experience.
type Skill struct {
	ID          string       `json:"id"`
	Name        string       `json:"name"`
	Type        SkillType    `json:"type"`
	Description string       `json:"description"`
	Steps       []SkillStep  `json:"steps"`
	Version     string       `json:"version"`
	Status      SkillStatus  `json:"status"`       // draft, validated, deprecated
	UsageCount  int          `json:"usage_count"`
	SuccessCount int         `json:"success_count"`
	FailureCount int         `json:"failure_count"`
	AvgDuration  float64     `json:"avg_duration_seconds"`
	Tags         []string     `json:"tags"`
	Source       string       `json:"source"`       // session id or "manual"
	CreatedAt    time.Time    `json:"created_at"`
	UpdatedAt    time.Time    `json:"updated_at"`
	LastUsed     *time.Time   `json:"last_used,omitempty"`
}

// SkillStep represents one step in a skill workflow.
type SkillStep struct {
	ID        string   `json:"id"`
	Order     int      `json:"order"`
	Action    string   `json:"action"`    // e.g., "read_file", "write_file", "shell", "multi_edit"
	Description string `json:"description"`
	Params      map[string]string `json:"params"`    // tool arguments
	Expected    string   `json:"expected,omitempty"` // expected output pattern
	Optional    bool     `json:"optional"`
}

// SkillStatus represents the validation status of a skill.
type SkillStatus string

const (
	SkillStatusDraft     SkillStatus = "draft"
	SkillStatusValidated SkillStatus = "validated"
	SkillStatusDeprecated SkillStatus = "deprecated"
)

// SkillFactory extracts, validates, and manages reusable skills from experience.
type SkillFactory struct {
	skills  map[string]*Skill
	mu      sync.RWMutex
	dir     string
}

// NewSkillFactory creates a new skill factory.
func NewSkillFactory(dir string) *SkillFactory {
	return &SkillFactory{
		skills: make(map[string]*Skill),
		dir:    dir,
	}
}

// Load loads all skills from disk.
func (sf *SkillFactory) Load() error {
	sf.mu.Lock()
	defer sf.mu.Unlock()

	skillDir := filepath.Join(sf.dir, "skills")
	if _, err := os.Stat(skillDir); os.IsNotExist(err) {
		return nil // no skills yet
	}

	entries, err := os.ReadDir(skillDir)
	if err != nil {
		return err
	}

	for _, entry := range entries {
		if !entry.IsDir() && filepath.Ext(entry.Name()) == ".json" {
			data, err := os.ReadFile(filepath.Join(skillDir, entry.Name()))
			if err != nil {
				continue
			}
			var skill Skill
			if err := json.Unmarshal(data, &skill); err != nil {
				continue
			}
			sf.skills[skill.ID] = &skill
		}
	}
	return nil
}

// Save persists all skills to disk.
func (sf *SkillFactory) Save() error {
	sf.mu.RLock()
	defer sf.mu.RUnlock()

	skillDir := filepath.Join(sf.dir, "skills")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		return err
	}

	for _, skill := range sf.skills {
		data, err := json.MarshalIndent(skill, "", "  ")
		if err != nil {
			return err
		}
		filename := fmt.Sprintf("%s.json", skill.ID)
		if err := os.WriteFile(filepath.Join(skillDir, filename), data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// Create creates a new skill from extracted steps.
func (sf *SkillFactory) Create(name, description, skillType string, steps []SkillStep, source string) (*Skill, error) {
	sf.mu.Lock()
	defer sf.mu.Unlock()

	id := fmt.Sprintf("skill-%d", time.Now().UnixNano())

	skill := &Skill{
		ID:          id,
		Name:        name,
		Type:        SkillType(skillType),
		Description: description,
		Steps:       steps,
		Version:     "1.0.0",
		Status:      SkillStatusDraft,
		Source:      source,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
	}

	sf.skills[id] = skill
	if err := sf.saveLocked(skill); err != nil {
		return nil, err
	}
	return skill, nil
}

// Get returns a skill by ID.
func (sf *SkillFactory) Get(id string) (*Skill, error) {
	sf.mu.RLock()
	defer sf.mu.RUnlock()

	skill, exists := sf.skills[id]
	if !exists {
		return nil, fmt.Errorf("skill %s not found", id)
	}
	return skill, nil
}

// GetAll returns all skills.
func (sf *SkillFactory) GetAll() []*Skill {
	sf.mu.RLock()
	defer sf.mu.RUnlock()

	skills := make([]*Skill, 0, len(sf.skills))
	for _, skill := range sf.skills {
		skills = append(skills, skill)
	}
	return skills
}

// GetValidated returns all validated skills.
func (sf *SkillFactory) GetValidated() []*Skill {
	sf.mu.RLock()
	defer sf.mu.RUnlock()

	var skills []*Skill
	for _, skill := range sf.skills {
		if skill.Status == SkillStatusValidated {
			skills = append(skills, skill)
		}
	}
	return skills
}

// GetByType returns skills of a given type.
func (sf *SkillFactory) GetByType(skillType SkillType) []*Skill {
	sf.mu.RLock()
	defer sf.mu.RUnlock()

	var skills []*Skill
	for _, skill := range sf.skills {
		if skill.Type == skillType {
			skills = append(skills, skill)
		}
	}
	return skills
}

// Search searches skills by query.
func (sf *SkillFactory) Search(query string) []*Skill {
	sf.mu.RLock()
	defer sf.mu.RUnlock()

	queryLower := strings.ToLower(query)
	var results []*Skill

	for _, skill := range sf.skills {
		score := 0
		if strings.Contains(strings.ToLower(skill.Name), queryLower) {
			score += 3
		}
		if strings.Contains(strings.ToLower(skill.Description), queryLower) {
			score += 2
		}
		for _, tag := range skill.Tags {
			if strings.EqualFold(tag, query) {
				score += 5
			}
		}
		if score > 0 {
			results = append(results, skill)
		}
	}

	// Sort by score then usage count
	sort.Slice(results, func(i, j int) bool {
		// Recompute scores
		scoreI := scoreSkill(results[i], queryLower)
		scoreJ := scoreSkill(results[j], queryLower)
		if scoreI != scoreJ {
			return scoreI > scoreJ
		}
		return results[i].UsageCount > results[j].UsageCount
	})

	return results
}

// RecordUsage records that a skill was used.
func (sf *SkillFactory) RecordUsage(id string, success bool, duration float64) error {
	sf.mu.Lock()
	defer sf.mu.Unlock()

	skill, exists := sf.skills[id]
	if !exists {
		return fmt.Errorf("skill %s not found", id)
	}

	skill.UsageCount++
	if success {
		skill.SuccessCount++
	} else {
		skill.FailureCount++
	}

	// Update running average duration
	if skill.UsageCount == 1 {
		skill.AvgDuration = duration
	} else {
		skill.AvgDuration = (skill.AvgDuration*float64(skill.UsageCount-1) + duration) / float64(skill.UsageCount)
	}

	now := time.Now()
	skill.LastUsed = &now
	skill.UpdatedAt = now

	return sf.saveLocked(skill)
}

// Validate marks a skill as validated after successful testing.
func (sf *SkillFactory) Validate(id string) error {
	sf.mu.Lock()
	defer sf.mu.Unlock()

	skill, exists := sf.skills[id]
	if !exists {
		return fmt.Errorf("skill %s not found", id)
	}

	skill.Status = SkillStatusValidated
	skill.UpdatedAt = time.Now()
	return sf.saveLocked(skill)
}

// Deprecate marks a skill as deprecated.
func (sf *SkillFactory) Deprecate(id string) error {
	sf.mu.Lock()
	defer sf.mu.Unlock()

	skill, exists := sf.skills[id]
	if !exists {
		return fmt.Errorf("skill %s not found", id)
	}

	skill.Status = SkillStatusDeprecated
	skill.UpdatedAt = time.Now()
	return sf.saveLocked(skill)
}

// saveLocked saves a single skill to disk (must be called with write lock held).
func (sf *SkillFactory) saveLocked(skill *Skill) error {
	if err := os.MkdirAll(filepath.Join(sf.dir, "skills"), 0o755); err != nil {
		return err
	}

	data, err := json.MarshalIndent(skill, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(sf.dir, "skills", skill.ID+".json"), data, 0o644)
}

// SuccessRate returns the success percentage (0-100) for a skill.
func (s *Skill) SuccessRate() int {
	if s.UsageCount == 0 {
		return 0
	}
	return int(float64(s.SuccessCount) / float64(s.UsageCount) * 100)
}

// scoreSkill computes a relevance score for a skill.
func scoreSkill(skill *Skill, queryLower string) int {
	score := 0
	if strings.Contains(strings.ToLower(skill.Name), queryLower) {
		score += 3
	}
	if strings.Contains(strings.ToLower(skill.Description), queryLower) {
		score += 2
	}
	for _, tag := range skill.Tags {
		if strings.EqualFold(tag, queryLower) {
			score += 5
		}
	}
	return score
}

// SuggestSkills suggests skills relevant to a given objective.
func (sf *SkillFactory) SuggestSkills(objective string) []*Skill {
	sf.mu.RLock()
	defer sf.mu.RUnlock()

	queryLower := strings.ToLower(objective)
	var scored []*Skill

	for _, skill := range sf.skills {
		if skill.Status != SkillStatusValidated {
			continue // only suggest validated skills
		}
		score := scoreSkill(skill, queryLower)
		if score > 0 {
			scored = append(scored, skill)
		}
	}

	sort.Slice(scored, func(i, j int) bool {
		scoreI := scoreSkill(scored[i], queryLower)
		scoreJ := scoreSkill(scored[j], queryLower)
		if scoreI != scoreJ {
			return scoreI > scoreJ
		}
		return scored[i].UsageCount > scored[j].UsageCount
	})

	return scored
}
