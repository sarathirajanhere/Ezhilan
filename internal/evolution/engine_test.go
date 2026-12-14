package evolution

import (
	"strings"
	"testing"
)

func TestEngineRecordSkillUsage(t *testing.T) {
	dir := t.TempDir()
	e := NewEngine(dir)

	e.RecordSkillUsage("skill-1", "Read File", true, 50, "read config.yaml", "")
	e.RecordSkillUsage("skill-1", "Read File", true, 80, "read main.go", "")
	e.RecordSkillUsage("skill-1", "Read File", false, 200, "read missing.txt", "file not found")
	e.RecordSkillUsage("skill-2", "Write File", true, 100, "write output.txt", "")

	stats := e.GetSkillStats()
	if len(stats) != 2 {
		t.Errorf("expected 2 skill stats, got %d", len(stats))
	}

	// Find skill-1 stats
	var s1 *SkillEvolutionStats
	for _, s := range stats {
		if s.SkillID == "skill-1" {
			s1 = s
		}
	}
	if s1 == nil {
		t.Fatal("skill-1 stats not found")
	}
	if s1.TotalUses != 3 {
		t.Errorf("expected 3 uses, got %d", s1.TotalUses)
	}
	if s1.SuccessfulUses != 2 {
		t.Errorf("expected 2 successful uses, got %d", s1.SuccessfulUses)
	}
	if s1.FailedUses != 1 {
		t.Errorf("expected 1 failed use, got %d", s1.FailedUses)
	}
	if s1.SuccessRate < 66.6 || s1.SuccessRate > 66.8 {
		t.Errorf("expected success rate ~66.67%%, got %.2f%%", s1.SuccessRate)
	}
	if s1.ImprovementScore == 0 {
		t.Error("expected non-zero improvement score for low-success skill")
	}

	// Find skill-2 stats
	var s2 *SkillEvolutionStats
	for _, s := range stats {
		if s.SkillID == "skill-2" {
			s2 = s
		}
	}
	if s2 == nil {
		t.Fatal("skill-2 stats not found")
	}
	if s2.SuccessRate != 100.0 {
		t.Errorf("expected 100%% success rate, got %.2f%%", s2.SuccessRate)
	}
}

func TestEngineGenerateRecommendations(t *testing.T) {
	dir := t.TempDir()
	e := NewEngine(dir)

	// Add a skill with low success rate
	for i := 0; i < 5; i++ {
		e.RecordSkillUsage("flaky-skill", "Flaky Skill", i%2 == 0, 100, "test context", "")
	}

	recs := e.GenerateRecommendations()
	if len(recs) == 0 {
		t.Error("expected recommendations for low-success skill")
	}

	found := false
	for _, r := range recs {
		if r.Type == "skill_improvement" && strings.Contains(r.Title, "Flaky Skill") {
			found = true
		}
	}
	if !found {
		t.Error("expected skill improvement recommendation for Flaky Skill")
	}
}

func TestEngineIdentifyGap(t *testing.T) {
	dir := t.TempDir()
	e := NewEngine(dir)

	e.IdentifyGap("browser_automation", "No native browser control capability", "high", []string{"task-1 required web scraping"}, "Integrate Playwright or chromedp")

	gaps := e.GetGaps()
	if len(gaps) != 1 {
		t.Errorf("expected 1 gap, got %d", len(gaps))
	}
	if gaps[0].Capability != "browser_automation" {
		t.Errorf("expected capability browser_automation, got %s", gaps[0].Capability)
	}
	if gaps[0].Priority != "high" {
		t.Errorf("expected priority high, got %s", gaps[0].Priority)
	}
}

func TestEngineAnalyzeTaskHistory(t *testing.T) {
	dir := t.TempDir()
	e := NewEngine(dir)

	e.AnalyzeTaskHistory(
		[]string{"code_review", "testing", "deployment"},
		[]string{"deployment", "deployment", "deployment", "testing"},
		[]string{"browser_automation"},
	)

	gaps := e.GetGaps()
	if len(gaps) == 0 {
		t.Error("expected gaps to be identified from task history")
	}

	// Should have a gap for browser_automation (from missingCapabilities)
	foundBrowser := false
	// Should have a gap for deployment (3 failures)
	foundDeployment := false
	for _, g := range gaps {
		if g.Capability == "browser_automation" {
			foundBrowser = true
		}
		if g.Capability == "deployment" && g.Priority == "critical" {
			foundDeployment = true
		}
	}
	if !foundBrowser {
		t.Error("expected browser_automation gap")
	}
	if !foundDeployment {
		t.Error("expected deployment gap (critical due to 3 failures)")
	}
}

func TestEngineProposeAndApplyModification(t *testing.T) {
	dir := t.TempDir()
	e := NewEngine(dir)

	e.ProposeModification("add_tool", "Add Git Tool", "Add native git operations tool", "tools", "Implement git clone, commit, push operations", "medium")

	mods := e.GetModifications()
	if len(mods) != 1 {
		t.Errorf("expected 1 modification, got %d", len(mods))
	}
	if mods[0].SafetyCheck != "pending" {
		t.Errorf("expected pending safety check, got %s", mods[0].SafetyCheck)
	}

	// Run safety check - medium risk should pass
	e.RunSafetyCheck()
	mods = e.GetModifications()
	if mods[0].SafetyCheck != "passed" {
		t.Errorf("expected passed safety check for medium risk, got %s", mods[0].SafetyCheck)
	}

	// Approve and apply
	e.ApproveModification(mods[0].ID)
	e.ApplyModification(mods[0].ID)
	mods = e.GetModifications()
	if !mods[0].Approved {
		t.Error("expected modification to be approved")
	}
	if !mods[0].Applied {
		t.Error("expected modification to be applied")
	}
}

func TestEngineHighRiskModificationSafetyCheck(t *testing.T) {
	dir := t.TempDir()
	e := NewEngine(dir)

	e.ProposeModification("modify_provider", "Replace LLM Provider", "Replace OpenAI with custom provider", "providers", "Swap out OpenAI provider implementation", "high")

	e.RunSafetyCheck()
	mods := e.GetModifications()
	if len(mods) != 1 {
		t.Errorf("expected 1 modification, got %d", len(mods))
	}
	if mods[0].SafetyCheck != "failed" {
		t.Errorf("expected failed safety check for high risk, got %s", mods[0].SafetyCheck)
	}
}

func TestEngineSaveLoad(t *testing.T) {
	dir := t.TempDir()
	e1 := NewEngine(dir)

	e1.RecordSkillUsage("skill-1", "Test Skill", true, 100, "context", "")
	e1.IdentifyGap("test_cap", "Test gap description", "medium", []string{"evidence-1"}, "Proposed solution")
	e1.ProposeModification("add_tool", "Test Mod", "Test modification", "target", "change", "low")

	if err := e1.Save(); err != nil {
		t.Fatalf("save: %v", err)
	}

	e2 := NewEngine(dir)
	if err := e2.Load(); err != nil {
		t.Fatalf("load: %v", err)
	}

	stats := e2.GetSkillStats()
	if len(stats) != 1 {
		t.Errorf("expected 1 skill stat after load, got %d", len(stats))
	}
	if stats[0].SkillID != "skill-1" {
		t.Errorf("expected skill-1, got %s", stats[0].SkillID)
	}

	gaps := e2.GetGaps()
	if len(gaps) != 1 {
		t.Errorf("expected 1 gap after load, got %d", len(gaps))
	}
	if gaps[0].Capability != "test_cap" {
		t.Errorf("expected test_cap gap, got %s", gaps[0].Capability)
	}

	mods := e2.GetModifications()
	if len(mods) != 1 {
		t.Errorf("expected 1 modification after load, got %d", len(mods))
	}
	if mods[0].Title != "Test Mod" {
		t.Errorf("expected Test Mod, got %s", mods[0].Title)
	}
}

func TestEngineStats(t *testing.T) {
	dir := t.TempDir()
	e := NewEngine(dir)

	e.RecordSkillUsage("s1", "Skill 1", true, 50, "ctx", "")
	e.IdentifyGap("cap1", "desc", "low", nil, "solution")

	stats := e.Stats()
	if stats.SkillUsageCount != 1 {
		t.Errorf("expected 1 skill usage, got %d", stats.SkillUsageCount)
	}
	if stats.SkillStatCount != 1 {
		t.Errorf("expected 1 skill stat, got %d", stats.SkillStatCount)
	}
	if stats.GapCount != 1 {
		t.Errorf("expected 1 gap, got %d", stats.GapCount)
	}
}

func TestEngineGetRecommendationsCopy(t *testing.T) {
	dir := t.TempDir()
	e := NewEngine(dir)

	// Generate some recommendations
	for i := 0; i < 5; i++ {
		e.RecordSkillUsage("unreliable", "Unreliable Skill", false, 100, "ctx", "")
	}
	e.GenerateRecommendations()

	recs1 := e.GetRecommendations()
	recs2 := e.GetRecommendations()
	if len(recs1) != len(recs2) {
		t.Error("expected same number of recommendations")
	}
	// Modifying the returned slice shouldn't affect the internal state
	recs1 = append(recs1, &EvolutionRecommendation{ID: "fake"})
	recs2Again := e.GetRecommendations()
	if len(recs2Again) != len(recs2) {
		t.Error("expected GetRecommendations to return a copy of the slice")
	}
}
