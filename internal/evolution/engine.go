package evolution

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// SkillUsageRecord tracks when a skill was used and its outcome.
type SkillUsageRecord struct {
	ID         string    `json:"id"`
	SkillID    string    `json:"skill_id"`
	SkillName  string    `json:"skill_name"`
	UsedAt     time.Time `json:"used_at"`
	Success    bool      `json:"success"`
	DurationMs int64     `json:"duration_ms"`
	Context    string    `json:"context"` // objective or task description
	Error      string    `json:"error,omitempty"`
}

// SkillEvolutionStats aggregates usage statistics for a skill.
type SkillEvolutionStats struct {
	SkillID          string    `json:"skill_id"`
	SkillName        string    `json:"skill_name"`
	TotalUses        int       `json:"total_uses"`
	SuccessfulUses   int       `json:"successful_uses"`
	FailedUses       int       `json:"failed_uses"`
	SuccessRate      float64   `json:"success_rate"`
	AvgDurationMs    int64     `json:"avg_duration_ms"`
	LastUsed         time.Time `json:"last_used"`
	ImprovementScore float64   `json:"improvement_score"` // 0-100, higher = needs more improvement
}

// EvolutionRecommendation is a suggested improvement to the system.
type EvolutionRecommendation struct {
	ID          string    `json:"id"`
	Type        string    `json:"type"`        // skill_improvement, new_tool, new_provider, architecture_change
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Reasoning   string    `json:"reasoning"`
	Confidence  float64   `json:"confidence"`  // 0.0 to 1.0
	Risk        string    `json:"risk"`        // low, medium, high
	Priority    string    `json:"priority"`    // low, medium, high, critical
	CreatedAt   time.Time `json:"created_at"`
	Applied     bool      `json:"applied"`
	AppliedAt   time.Time `json:"applied_at,omitempty"`
}

// ArchitectureGap is an identified missing capability.
type ArchitectureGap struct {
	ID          string    `json:"id"`
	Capability  string    `json:"capability"`   // e.g., "browser_automation", "code_profiling"
	Description string    `json:"description"`
	Priority    string    `json:"priority"`     // low, medium, high, critical
	Evidence    []string  `json:"evidence"`     // task IDs or patterns that reveal the gap
	ProposedSolution string `json:"proposed_solution"`
	CreatedAt   time.Time `json:"created_at"`
}

// SelfModification is a proposed change to the system architecture.
type SelfModification struct {
	ID           string    `json:"id"`
	Type         string    `json:"type"`         // add_tool, modify_provider, adjust_limit, new_workflow
	Title        string    `json:"title"`
	Description  string    `json:"description"`
	Target       string    `json:"target"`       // component being modified
	Change       string    `json:"change"`       // what to change
	SafetyCheck  string    `json:"safety_check"` // passed, failed, pending
	RiskLevel    string    `json:"risk_level"`   // low, medium, high
	ProposedAt   time.Time `json:"proposed_at"`
	Approved     bool      `json:"approved"`
	Applied      bool      `json:"applied"`
}

// Engine manages self-evolution of the architecture.
type Engine struct {
	mu            sync.RWMutex
	skillUsage    []SkillUsageRecord
	skillStats    map[string]*SkillEvolutionStats
	recommendations []*EvolutionRecommendation
	gaps          []*ArchitectureGap
	modifications []*SelfModification
	dir           string
	nextSkillID   int
	nextRecID     int
	nextGapID     int
	nextModID     int
}

// NewEngine creates a new self-evolution engine.
func NewEngine(dir string) *Engine {
	return &Engine{
		skillUsage:     make([]SkillUsageRecord, 0),
		skillStats:     make(map[string]*SkillEvolutionStats),
		recommendations: make([]*EvolutionRecommendation, 0),
		gaps:           make([]*ArchitectureGap, 0),
		modifications:  make([]*SelfModification, 0),
		dir:            dir,
	}
}

// Load loads stored evolution data from disk.
func (e *Engine) Load() error {
	e.mu.Lock()
	defer e.mu.Unlock()

	usagePath := filepath.Join(e.dir, "skill_usage.json")
	recsPath := filepath.Join(e.dir, "recommendations.json")
	gapsPath := filepath.Join(e.dir, "gaps.json")
	modsPath := filepath.Join(e.dir, "modifications.json")

	for _, p := range []string{usagePath, recsPath, gapsPath, modsPath} {
		if _, err := os.Stat(p); os.IsNotExist(err) {
			continue
		}
	}

	data, err := os.ReadFile(usagePath)
	if err != nil {
		return err
	}
	var usage []SkillUsageRecord
	if err := json.Unmarshal(data, &usage); err == nil {
		e.skillUsage = usage
		for _, u := range usage {
			if u.ID > fmt.Sprintf("su-%d", e.nextSkillID) {
				var n int
				fmt.Sscanf(u.ID, "su-%d", &n)
				if n >= e.nextSkillID {
					e.nextSkillID = n + 1
				}
			}
		}
		e.recomputeStatsLocked()
	}

	data, err = os.ReadFile(recsPath)
	if err != nil {
		return err
	}
	var recs []*EvolutionRecommendation
	if err := json.Unmarshal(data, &recs); err == nil {
		e.recommendations = recs
		for _, r := range recs {
			var n int
			fmt.Sscanf(r.ID, "ev-%d", &n)
			if n >= e.nextRecID {
				e.nextRecID = n + 1
			}
		}
	}

	data, err = os.ReadFile(gapsPath)
	if err != nil {
		return err
	}
	var gaps []*ArchitectureGap
	if err := json.Unmarshal(data, &gaps); err == nil {
		e.gaps = gaps
		for _, g := range gaps {
			var n int
			fmt.Sscanf(g.ID, "ag-%d", &n)
			if n >= e.nextGapID {
				e.nextGapID = n + 1
			}
		}
	}

	data, err = os.ReadFile(modsPath)
	if err != nil {
		return err
	}
	var mods []*SelfModification
	if err := json.Unmarshal(data, &mods); err == nil {
		e.modifications = mods
		for _, m := range mods {
			var n int
			fmt.Sscanf(m.ID, "sm-%d", &n)
			if n >= e.nextModID {
				e.nextModID = n + 1
			}
		}
	}

	return nil
}

// Save persists evolution data to disk.
func (e *Engine) Save() error {
	e.mu.RLock()
	defer e.mu.RUnlock()

	if err := os.MkdirAll(e.dir, 0o755); err != nil {
		return err
	}

	entities := []struct {
		name string
		data interface{}
	}{
		{"skill_usage.json", e.skillUsage},
		{"recommendations.json", e.recommendations},
		{"gaps.json", e.gaps},
		{"modifications.json", e.modifications},
	}

	for _, ent := range entities {
		data, err := json.MarshalIndent(ent.data, "", "  ")
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(e.dir, ent.name), data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// RecordSkillUsage records that a skill was used with a given outcome.
func (e *Engine) RecordSkillUsage(skillID, skillName string, success bool, durationMs int64, context string, errorMsg string) {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.nextSkillID++
	record := SkillUsageRecord{
		ID:         fmt.Sprintf("su-%d", e.nextSkillID),
		SkillID:    skillID,
		SkillName:  skillName,
		UsedAt:     time.Now(),
		Success:    success,
		DurationMs: durationMs,
		Context:    context,
		Error:      errorMsg,
	}
	e.skillUsage = append(e.skillUsage, record)
	e.recomputeStatsLocked()
}

// recomputeStatsLocked recalculates aggregated stats from raw usage records.
func (e *Engine) recomputeStatsLocked() {
	e.skillStats = make(map[string]*SkillEvolutionStats)

	for _, u := range e.skillUsage {
		stats, exists := e.skillStats[u.SkillID]
		if !exists {
			stats = &SkillEvolutionStats{
				SkillID:    u.SkillID,
				SkillName:  u.SkillName,
				LastUsed:   u.UsedAt,
			}
			e.skillStats[u.SkillID] = stats
		}
		stats.TotalUses++
		if u.Success {
			stats.SuccessfulUses++
		} else {
			stats.FailedUses++
		}
		stats.SuccessRate = float64(stats.SuccessfulUses) / float64(stats.TotalUses) * 100
		stats.AvgDurationMs = (stats.AvgDurationMs*int64(stats.TotalUses-1) + u.DurationMs) / int64(stats.TotalUses)
		if u.UsedAt.After(stats.LastUsed) {
			stats.LastUsed = u.UsedAt
		}

		// Improvement score: low success rate + high usage = high improvement need
		usageFactor := float64(stats.TotalUses) / 10.0 // cap influence at 10 uses
		if usageFactor > 1.0 {
			usageFactor = 1.0
		}
		failureFactor := (100.0 - stats.SuccessRate) / 100.0
		stats.ImprovementScore = usageFactor * failureFactor * 100
	}
}

// GetSkillStats returns all skill evolution statistics.
func (e *Engine) GetSkillStats() []*SkillEvolutionStats {
	e.mu.RLock()
	defer e.mu.RUnlock()

	stats := make([]*SkillEvolutionStats, 0, len(e.skillStats))
	for _, s := range e.skillStats {
		stats = append(stats, s)
	}
	sort.Slice(stats, func(i, j int) bool {
		return stats[i].ImprovementScore > stats[j].ImprovementScore
	})
	return stats
}

// GenerateRecommendations analyzes usage patterns and generates improvement recommendations.
func (e *Engine) GenerateRecommendations() []*EvolutionRecommendation {
	e.mu.Lock()
	defer e.mu.Unlock()

	var recs []*EvolutionRecommendation

	// 1. Skills with low success rate and high usage need improvement
	for _, stats := range e.skillStats {
		if stats.TotalUses >= 3 && stats.SuccessRate < 70 {
			recs = append(recs, &EvolutionRecommendation{
				ID:          fmt.Sprintf("ev-%d", e.nextRecID),
				Type:        "skill_improvement",
				Title:       "Improve skill: " + stats.SkillName,
				Description: fmt.Sprintf("Skill '%s' has %d uses with %.1f%% success rate. Consider revising its implementation or adding better error handling.", stats.SkillName, stats.TotalUses, stats.SuccessRate),
				Reasoning:   fmt.Sprintf("Low success rate (%.1f%%) with %d total uses indicates reliability issues", stats.SuccessRate, stats.TotalUses),
				Confidence:  0.8,
				Risk:        "low",
				Priority:    "high",
				CreatedAt:   time.Now(),
			})
			e.nextRecID++
		}
	}

	// 2. Skills never used but exist might need better discovery
	for _, stats := range e.skillStats {
		if stats.TotalUses == 0 {
			recs = append(recs, &EvolutionRecommendation{
				ID:          fmt.Sprintf("ev-%d", e.nextRecID),
				Type:        "skill_discovery",
				Title:       "Promote unused skill: " + stats.SkillName,
				Description: fmt.Sprintf("Skill '%s' has never been used. Consider improving its visibility or auto-suggestion triggers.", stats.SkillName),
				Reasoning:   "Unused skill indicates poor discoverability",
				Confidence:  0.5,
				Risk:        "low",
				Priority:    "low",
				CreatedAt:   time.Now(),
			})
			e.nextRecID++
		}
	}

	// 3. Architecture gaps
	for _, gap := range e.gaps {
		if gap.ProposedSolution != "" {
			recs = append(recs, &EvolutionRecommendation{
				ID:          fmt.Sprintf("ev-%d", e.nextRecID),
				Type:        "architecture_change",
				Title:       "Address gap: " + gap.Capability,
				Description: gap.Description,
				Reasoning:   fmt.Sprintf("Identified gap in %s capability: %s", gap.Capability, gap.Description),
				Confidence:  0.7,
				Risk:        "medium",
				Priority:    gap.Priority,
				CreatedAt:   time.Now(),
			})
			e.nextRecID++
		}
	}

	e.recommendations = recs
	return recs
}

// GetRecommendations returns all evolution recommendations.
func (e *Engine) GetRecommendations() []*EvolutionRecommendation {
	e.mu.RLock()
	defer e.mu.RUnlock()

	recs := make([]*EvolutionRecommendation, len(e.recommendations))
	copy(recs, e.recommendations)
	return recs
}

// IdentifyGap adds a new architecture gap.
func (e *Engine) IdentifyGap(capability, description, priority string, evidence []string, proposedSolution string) {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.nextGapID++
	gap := &ArchitectureGap{
		ID:                fmt.Sprintf("ag-%d", e.nextGapID),
		Capability:        capability,
		Description:       description,
		Priority:          priority,
		Evidence:          evidence,
		ProposedSolution:  proposedSolution,
		CreatedAt:         time.Now(),
	}
	e.gaps = append(e.gaps, gap)
}

// GetGaps returns all architecture gaps.
func (e *Engine) GetGaps() []*ArchitectureGap {
	e.mu.RLock()
	defer e.mu.RUnlock()

	gaps := make([]*ArchitectureGap, len(e.gaps))
	copy(gaps, e.gaps)
	return gaps
}

// ProposeModification creates a proposed self-modification.
func (e *Engine) ProposeModification(modType, title, description, target, change, riskLevel string) {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.nextModID++
	mod := &SelfModification{
		ID:          fmt.Sprintf("sm-%d", e.nextModID),
		Type:        modType,
		Title:       title,
		Description: description,
		Target:      target,
		Change:      change,
		SafetyCheck: "pending",
		RiskLevel:   riskLevel,
		ProposedAt:  time.Now(),
	}
	e.modifications = append(e.modifications, mod)
}

// GetModifications returns all proposed self-modifications.
func (e *Engine) GetModifications() []*SelfModification {
	e.mu.RLock()
	defer e.mu.RUnlock()

	mods := make([]*SelfModification, len(e.modifications))
	copy(mods, e.modifications)
	return mods
}

// ApproveModification approves a proposed modification.
func (e *Engine) ApproveModification(modID string) {
	e.mu.Lock()
	defer e.mu.Unlock()

	for _, m := range e.modifications {
		if m.ID == modID {
			m.Approved = true
			return
		}
	}
}

// ApplyModification marks a modification as applied.
func (e *Engine) ApplyModification(modID string) {
	e.mu.Lock()
	defer e.mu.Unlock()

	for _, m := range e.modifications {
		if m.ID == modID {
			m.Applied = true
			return
		}
	}
}

// RunSafetyCheck performs a safety check on all pending modifications.
func (e *Engine) RunSafetyCheck() {
	e.mu.Lock()
	defer e.mu.Unlock()

	for _, m := range e.modifications {
		if m.SafetyCheck == "pending" {
			// High-risk modifications require manual approval
			if m.RiskLevel == "high" {
				m.SafetyCheck = "failed"
			} else {
				m.SafetyCheck = "passed"
			}
		}
	}
}

// Stats returns engine statistics.
type Stats struct {
	SkillUsageCount    int `json:"skill_usage_count"`
	SkillStatCount     int `json:"skill_stat_count"`
	RecommendationCount int `json:"recommendation_count"`
	GapCount           int `json:"gap_count"`
	ModificationCount  int `json:"modification_count"`
}

// Stats returns engine statistics.
func (e *Engine) Stats() Stats {
	e.mu.RLock()
	defer e.mu.RUnlock()

	return Stats{
		SkillUsageCount:     len(e.skillUsage),
		SkillStatCount:      len(e.skillStats),
		RecommendationCount: len(e.recommendations),
		GapCount:            len(e.gaps),
		ModificationCount:   len(e.modifications),
	}
}

// AnalyzeTaskHistory analyzes task history to identify architecture gaps.
func (e *Engine) AnalyzeTaskHistory(taskTypes []string, failedTaskTypes []string, missingCapabilities []string) {
	e.mu.Lock()
	defer e.mu.Unlock()

	// Identify gaps from missing capabilities (inline to avoid reentrant lock)
	for _, cap := range missingCapabilities {
		e.nextGapID++
		gap := &ArchitectureGap{
			ID:                fmt.Sprintf("ag-%d", e.nextGapID),
			Capability:        cap,
			Description:       fmt.Sprintf("No native support for %s capability identified from task history", cap),
			Priority:          "high",
			Evidence:          missingCapabilities,
			ProposedSolution:  fmt.Sprintf("Implement %s module or integrate external tool", cap),
			CreatedAt:         time.Now(),
		}
		e.gaps = append(e.gaps, gap)
	}

	// Identify gaps from frequently failing task types
	typeCount := make(map[string]int)
	for _, t := range failedTaskTypes {
		typeCount[t]++
	}
	for t, count := range typeCount {
		if count >= 3 {
			e.nextGapID++
			gap := &ArchitectureGap{
				ID:                fmt.Sprintf("ag-%d", e.nextGapID),
				Capability:        t,
				Description:       fmt.Sprintf("Task type '%s' has failed %d times, suggesting missing or inadequate tooling", t, count),
				Priority:          "critical",
				Evidence:          []string{fmt.Sprintf("%d failures in %s", count, t)},
				ProposedSolution:  fmt.Sprintf("Improve tooling or add specialized agent for %s", t),
				CreatedAt:         time.Now(),
			}
			e.gaps = append(e.gaps, gap)
		}
	}
}
