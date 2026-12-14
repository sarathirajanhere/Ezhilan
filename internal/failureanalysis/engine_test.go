package failureanalysis

import (
	"testing"
)

func TestEngineRecordErrorAndCluster(t *testing.T) {
	dir := t.TempDir()
	e := NewEngine(dir)

	record := e.RecordError(
		"connection refused: dial tcp 127.0.0.1:8080",
		"connection_refused",
		"/src/client.go:42 +0x1a net.Dial\n/src/main.go:10 +0x5 main.main",
		map[string]string{"operation": "llm_chat", "model": "gpt-4"},
		"critical",
	)

	if record.ID == "" {
		t.Error("error record ID should not be empty")
	}
	if record.ErrorType != "connection_refused" {
		t.Errorf("expected error_type connection_refused, got %s", record.ErrorType)
	}
	if len(record.StackFrames) == 0 {
		t.Error("expected stack frames to be parsed")
	}
	if record.ClusterID == "" {
		t.Error("cluster ID should not be empty")
	}

	// Record a similar error - should go to same cluster
	record2 := e.RecordError(
		"connection refused: dial tcp 127.0.0.1:8080",
		"connection_refused",
		"/src/client.go:45 +0x1a net.Dial\n/src/main.go:10 +0x5 main.main",
		map[string]string{"operation": "llm_chat", "model": "gpt-4"},
		"high",
	)

	if record2.ClusterID != record.ClusterID {
		t.Errorf("expected same cluster ID, got %s vs %s", record2.ClusterID, record.ClusterID)
	}

	clusters := e.GetClusters()
	if len(clusters) != 1 {
		t.Errorf("expected 1 cluster, got %d", len(clusters))
	}
	if clusters[0].Occurrences != 2 {
		t.Errorf("expected 2 occurrences, got %d", clusters[0].Occurrences)
	}
}

func TestEngineDefaultPatterns(t *testing.T) {
	dir := t.TempDir()
	e := NewEngine(dir)
	e.RegisterDefaultPatterns()

	patterns := e.GetPatterns()
	if len(patterns) != 5 {
		t.Errorf("expected 5 default patterns, got %d", len(patterns))
	}

	// Record a timeout error - should match the timeout pattern
	e.RecordError(
		"context deadline exceeded",
		"timeout",
		"/src/client.go:10 +0x5 http.client.Do",
		map[string]string{"operation": "llm_chat"},
		"high",
	)

	clusters := e.GetClusters()
	if len(clusters) == 0 {
		t.Fatal("expected at least one cluster")
	}
	c := clusters[0]
	if c.PatternID == "" {
		t.Error("expected cluster to match a pattern")
	}
	if c.RootCause == "" {
		t.Error("expected root cause to be set from pattern")
	}
	if c.FixSuggestion == "" {
		t.Error("expected fix suggestion to be set from pattern")
	}
}

func TestEngineRootCauseAnalysis(t *testing.T) {
	dir := t.TempDir()
	e := NewEngine(dir)
	e.RegisterDefaultPatterns()

	e.RecordError(
		"connection refused: dial tcp 127.0.0.1:8080",
		"connection_refused",
		"/src/client.go:42 +0x1a net.Dial",
		map[string]string{"operation": "llm_chat"},
		"critical",
	)

	analyses := e.GetAnalyses()
	if len(analyses) == 0 {
		t.Fatal("expected at least one analysis")
	}
	a := analyses[0]
	if a.ClusterID == "" {
		t.Error("analysis cluster ID should not be empty")
	}
	if a.RootCause == "" {
		t.Error("root cause should not be empty")
	}
	if a.FixSuggestion == "" {
		t.Error("fix suggestion should not be empty")
	}
	if a.Confidence <= 0 || a.Confidence > 1 {
		t.Errorf("confidence should be between 0 and 1, got %f", a.Confidence)
	}
}

func TestEngineResolveCluster(t *testing.T) {
	dir := t.TempDir()
	e := NewEngine(dir)

	e.RecordError(
		"test error",
		"test_error",
		"/src/test.go:10 +0x5 test.func",
		nil,
		"low",
	)

	clusters := e.GetClusters()
	if len(clusters) == 0 {
		t.Fatal("expected at least one cluster")
	}
	clusterID := clusters[0].ID

	e.ResolveCluster(clusterID, "fixed by restarting service")

	c := clusters[0]
	if !c.Resolved {
		t.Error("cluster should be marked resolved")
	}
	if c.Resolution != "fixed by restarting service" {
		t.Errorf("expected resolution 'fixed by restarting service', got %s", c.Resolution)
	}

	stats := e.Stats()
	if stats.ResolvedCount != 1 {
		t.Errorf("expected 1 resolved cluster, got %d", stats.ResolvedCount)
	}
	if stats.UnresolvedCount != 0 {
		t.Errorf("expected 0 unresolved clusters, got %d", stats.UnresolvedCount)
	}
}

func TestEngineStats(t *testing.T) {
	dir := t.TempDir()
	e := NewEngine(dir)

	e.RecordError("err1", "type1", "/src/a.go:1 +0x1 a.func", nil, "low")
	e.RecordError("err2", "type2", "/src/b.go:2 +0x2 b.func", nil, "high")

	stats := e.Stats()
	if stats.ErrorCount != 2 {
		t.Errorf("expected 2 errors, got %d", stats.ErrorCount)
	}
	if stats.ClusterCount != 2 {
		t.Errorf("expected 2 clusters, got %d", stats.ClusterCount)
	}
}

func TestEngineSaveLoad(t *testing.T) {
	dir := t.TempDir()
	e1 := NewEngine(dir)
	e1.RegisterDefaultPatterns()

	e1.RecordError(
		"connection refused: dial tcp 127.0.0.1:8080",
		"connection_refused",
		"/src/client.go:42 +0x1a net.Dial",
		nil,
		"critical",
	)

	if err := e1.Save(); err != nil {
		t.Fatalf("save: %v", err)
	}

	e2 := NewEngine(dir)
	if err := e2.Load(); err != nil {
		t.Fatalf("load: %v", err)
	}

	patterns := e2.GetPatterns()
	if len(patterns) != 5 {
		t.Errorf("expected 5 patterns after load, got %d", len(patterns))
	}

	clusters := e2.GetClusters()
	if len(clusters) != 1 {
		t.Errorf("expected 1 cluster after load, got %d", len(clusters))
	}
	if clusters[0].PatternID == "" {
		t.Error("expected cluster to have pattern ID after load")
	}
}

func TestEngineParseStackTrace(t *testing.T) {
	stack := `/src/client.go:42 +0x1a net.Dial
/src/main.go:10 +0x5 main.main
/usr/local/go/runtime/proc.go:200 +0x3a runtime.main`
	frames := parseStackTrace(stack)
	if len(frames) != 3 {
		t.Errorf("expected 3 frames, got %d", len(frames))
	}
	if frames[0].File != "/src/client.go" {
		t.Errorf("expected file /src/client.go, got %s", frames[0].File)
	}
	if frames[0].Line != 42 {
		t.Errorf("expected line 42, got %d", frames[0].Line)
	}
	if frames[0].Function != "net.Dial" {
		t.Errorf("expected function net.Dial, got %s", frames[0].Function)
	}
}

func TestEngineEmptyStackTrace(t *testing.T) {
	frames := parseStackTrace("")
	if len(frames) != 0 {
		t.Errorf("expected 0 frames for empty trace, got %d", len(frames))
	}
}

func TestEngineSimilarMessages(t *testing.T) {
	if !similarMessages("connection refused: dial tcp 127.0.0.1:8080", "connection refused: dial tcp 127.0.0.1:9090") {
		t.Error("expected similar messages to be similar")
	}
	if similarMessages("connection refused", "file not found") {
		t.Error("expected different messages to not be similar")
	}
}

func TestEngineGetClustersBySeverity(t *testing.T) {
	dir := t.TempDir()
	e := NewEngine(dir)

	e.RecordError("err1", "type1", "/src/a.go:1 +0x1 a.func", nil, "low")
	e.RecordError("err2", "type2", "/src/b.go:2 +0x2 b.func", nil, "high")
	e.RecordError("err3", "type3", "/src/c.go:3 +0x3 c.func", nil, "high")

	highClusters := e.GetClustersBySeverity("high")
	if len(highClusters) != 2 {
		t.Errorf("expected 2 high severity clusters, got %d", len(highClusters))
	}

	lowClusters := e.GetClustersBySeverity("low")
	if len(lowClusters) != 1 {
		t.Errorf("expected 1 low severity cluster, got %d", len(lowClusters))
	}
}

func TestEngineRegisterCustomPattern(t *testing.T) {
	dir := t.TempDir()
	e := NewEngine(dir)

	custom := &FailurePattern{
		Name:             "Custom Pattern",
		Description:      "A custom failure pattern",
		SignatureRegex:   `(?i)custom error`,
		RootCause:        "Custom root cause",
		FixSuggestion:    "Custom fix",
		Severity:         "medium",
		Tags:             []string{"custom"},
	}
	e.RegisterPattern(custom)

	if custom.ID == "" {
		t.Error("custom pattern ID should be auto-assigned")
	}

	patterns := e.GetPatterns()
	if len(patterns) != 1 {
		t.Errorf("expected 1 pattern, got %d", len(patterns))
	}
	if patterns[0].Name != "Custom Pattern" {
		t.Errorf("expected pattern name 'Custom Pattern', got %s", patterns[0].Name)
	}
}

func TestEngineAnalysisForCluster(t *testing.T) {
	dir := t.TempDir()
	e := NewEngine(dir)

	e.RecordError(
		"test error",
		"test_error",
		"/src/test.go:10 +0x5 test.func",
		nil,
		"low",
	)

	clusters := e.GetClusters()
	if len(clusters) == 0 {
		t.Fatal("expected at least one cluster")
	}
	clusterID := clusters[0].ID

	analysis := e.GetAnalysisForCluster(clusterID)
	if analysis == nil {
		t.Fatal("expected analysis for cluster")
	}
	if analysis.ClusterID != clusterID {
		t.Errorf("expected cluster ID %s, got %s", clusterID, analysis.ClusterID)
	}
}
