package performance

import (
	"path/filepath"
	"testing"
)

func TestEngineRecordAndProfile(t *testing.T) {
	dir := t.TempDir()
	e := NewEngine(dir)

	e.Record(MetricExecutionTime, "llm_chat", 1500.0, "ms", map[string]string{"model": "gpt-4"})
	e.Record(MetricExecutionTime, "llm_chat", 800.0, "ms", map[string]string{"model": "gpt-4"})
	e.Record(MetricExecutionTime, "llm_chat", 3000.0, "ms", map[string]string{"model": "gpt-4"})
	e.Record(MetricExecutionTime, "read_file", 50.0, "ms", map[string]string{"size": "1KB"})

	profiles := e.GetProfiles()
	if len(profiles) != 2 {
		t.Errorf("expected 2 profiles, got %d", len(profiles))
	}

	llmProfile := findProfile(profiles, "llm_chat", MetricExecutionTime)
	if llmProfile == nil {
		t.Fatal("llm_chat profile not found")
	}
	if llmProfile.Count != 3 {
		t.Errorf("expected count 3, got %d", llmProfile.Count)
	}
	if llmProfile.Min != 800.0 {
		t.Errorf("expected min 800, got %f", llmProfile.Min)
	}
	if llmProfile.Max != 3000.0 {
		t.Errorf("expected max 3000, got %f", llmProfile.Max)
	}
}

func TestEnginePercentiles(t *testing.T) {
	dir := t.TempDir()
	e := NewEngine(dir)

	// Record 100 values from 1 to 100
	for i := 1; i <= 100; i++ {
		e.Record(MetricExecutionTime, "op1", float64(i), "ms", nil)
	}

	profile := findProfile(e.GetProfiles(), "op1", MetricExecutionTime)
	if profile == nil {
		t.Fatal("op1 profile not found")
	}
	// p50 should be around 50.5
	if profile.P50 < 40 || profile.P50 > 60 {
		t.Errorf("expected p50 around 50, got %f", profile.P50)
	}
	// p95 should be around 95.05
	if profile.P95 < 85 || profile.P95 > 100 {
		t.Errorf("expected p95 around 95, got %f", profile.P95)
	}
}

func TestEngineBottleneckDetection(t *testing.T) {
	dir := t.TempDir()
	e := NewEngine(dir)

	// Set a baseline
	e.SetBaseline("slow_op", MetricExecutionTime, 100.0, 150.0, 10)

	// Record values much slower than baseline
	for i := 0; i < 5; i++ {
		e.Record(MetricExecutionTime, "slow_op", 500.0, "ms", nil)
	}

	bottlenecks := e.GetBottlenecks()
	if len(bottlenecks) == 0 {
		t.Error("expected at least one bottleneck")
	}
	b := bottlenecks[0]
	if b.Operation != "slow_op" {
		t.Errorf("expected operation slow_op, got %s", b.Operation)
	}
	if b.Ratio < 3.0 {
		t.Errorf("expected ratio >= 3.0, got %f", b.Ratio)
	}
	if b.Severity != "high" && b.Severity != "critical" && b.Severity != "medium" {
		t.Errorf("unexpected severity: %s", b.Severity)
	}
	if len(b.Suggestions) == 0 {
		t.Error("expected suggestions for bottleneck")
	}
}

func TestEngineNoBottleneckBelowThreshold(t *testing.T) {
	dir := t.TempDir()
	e := NewEngine(dir)

	e.SetBaseline("fast_op", MetricExecutionTime, 100.0, 150.0, 10)

	// Record values close to baseline (ratio < 1.5)
	for i := 0; i < 5; i++ {
		e.Record(MetricExecutionTime, "fast_op", 120.0, "ms", nil)
	}

	bottlenecks := e.GetBottlenecks()
	if len(bottlenecks) != 0 {
		t.Errorf("expected no bottlenecks, got %d", len(bottlenecks))
	}
}

func TestEngineSaveLoad(t *testing.T) {
	dir := t.TempDir()
	e1 := NewEngine(dir)

	e1.Record(MetricExecutionTime, "persist_op", 42.0, "ms", nil)
	e1.SetBaseline("persist_op", MetricExecutionTime, 42.0, 50.0, 5)

	if err := e1.Save(); err != nil {
		t.Fatalf("save: %v", err)
	}

	e2 := NewEngine(dir)
	if err := e2.Load(); err != nil {
		t.Fatalf("load: %v", err)
	}

	profiles := e2.GetProfiles()
	if len(profiles) == 0 {
		t.Error("expected profiles after load")
	}
	baselines := e2.Stats()
	if baselines.BaselineCount != 1 {
		t.Errorf("expected 1 baseline, got %d", baselines.BaselineCount)
	}
}

func TestEngineStats(t *testing.T) {
	dir := t.TempDir()
	e := NewEngine(dir)

	e.Record(MetricExecutionTime, "op_a", 10.0, "ms", nil)
	e.Record(MetricTokenUsage, "op_a", 100.0, "tokens", nil)

	stats := e.Stats()
	if stats.MetricCount != 2 {
		t.Errorf("expected 2 metrics, got %d", stats.MetricCount)
	}
	if stats.ProfileCount != 2 {
		t.Errorf("expected 2 profiles, got %d", stats.ProfileCount)
	}
}

func TestEngineGenerateSuggestions(t *testing.T) {
	dir := t.TempDir()
	e := NewEngine(dir)

	e.SetBaseline("expensive_op", MetricExecutionTime, 100.0, 150.0, 10)
	for i := 0; i < 5; i++ {
		e.Record(MetricExecutionTime, "expensive_op", 1000.0, "ms", nil)
	}

	suggestions := e.GenerateSuggestions()
	if len(suggestions) == 0 {
		t.Error("expected suggestions to be generated")
	}
	for _, s := range suggestions {
		if s.Operation != "expensive_op" {
			t.Errorf("expected operation expensive_op, got %s", s.Operation)
		}
		if s.ID == "" {
			t.Error("suggestion ID should not be empty")
		}
	}
}

func TestEngineMultipleMetricTypes(t *testing.T) {
	dir := t.TempDir()
	e := NewEngine(dir)

	e.Record(MetricExecutionTime, "multi_op", 100.0, "ms", nil)
	e.Record(MetricTokenUsage, "multi_op", 500.0, "tokens", nil)
	e.Record(MetricCost, "multi_op", 0.005, "USD", nil)
	e.Record(MetricMemoryUsage, "multi_op", 10.0, "MB", nil)

	profiles := e.GetProfiles()
	if len(profiles) != 4 {
		t.Errorf("expected 4 profiles (one per metric type), got %d", len(profiles))
	}
}

func TestEngineMetricCap(t *testing.T) {
	dir := t.TempDir()
	e := NewEngine(dir)
	e.maxMetrics = 5

	for i := 0; i < 20; i++ {
		e.Record(MetricExecutionTime, "cap_op", float64(i), "ms", nil)
	}

	stats := e.Stats()
	if stats.MetricCount > 5 {
		t.Errorf("expected metrics capped at 5, got %d", stats.MetricCount)
	}
}

func findProfile(profiles []*Profile, operation string, metricType MetricType) *Profile {
	for _, p := range profiles {
		if p.Operation == operation && p.MetricType == metricType {
			return p
		}
	}
	return nil
}

func TestEngineLoadNoData(t *testing.T) {
	dir := t.TempDir()
	e := NewEngine(dir)
	if err := e.Load(); err != nil {
		t.Fatalf("load with no data: %v", err)
	}
}

func TestEngineBottleneckSeverityLevels(t *testing.T) {
	dir := t.TempDir()
	e := NewEngine(dir)

	// Test critical (ratio >= 5)
	e.SetBaseline("crit_op", MetricExecutionTime, 100.0, 150.0, 10)
	for i := 0; i < 3; i++ {
		e.Record(MetricExecutionTime, "crit_op", 600.0, "ms", nil) // ratio 6x
	}
	b := e.GetBottlenecks()[0]
	if b.Severity != "critical" {
		t.Errorf("expected critical, got %s", b.Severity)
	}

	// Test high (ratio >= 3)
	e2 := NewEngine(filepath.Join(dir, "e2"))
	e2.SetBaseline("high_op", MetricExecutionTime, 100.0, 150.0, 10)
	for i := 0; i < 3; i++ {
		e2.Record(MetricExecutionTime, "high_op", 400.0, "ms", nil) // ratio 4x
	}
	b2 := e2.GetBottlenecks()[0]
	if b2.Severity != "high" {
		t.Errorf("expected high, got %s", b2.Severity)
	}
}
