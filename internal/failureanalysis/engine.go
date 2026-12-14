package failureanalysis

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

// ErrorRecord represents a single error occurrence.
type ErrorRecord struct {
	ID          string            `json:"id"`
	Timestamp   time.Time         `json:"timestamp"`
	Message     string            `json:"message"`
	ErrorType   string            `json:"error_type"`       // e.g., "panic", "timeout", "connection_refused", "permission_denied"
	StackTrace  string            `json:"stack_trace"`
	StackFrames []StackFrame      `json:"stack_frames"`
	Context     map[string]string `json:"context"`          // operation, file, model, etc.
	Severity    string            `json:"severity"`         // low, medium, high, critical
	Resolved    bool              `json:"resolved"`
	Resolution  string            `json:"resolution,omitempty"`
	ClusterID   string            `json:"cluster_id,omitempty"`
}

// StackFrame represents a single frame in a stack trace.
type StackFrame struct {
	Function string `json:"function"`
	File     string `json:"file"`
	Line     int    `json:"line"`
	Column   int    `json:"column"`
}

// ErrorCluster groups similar errors by signature.
type ErrorCluster struct {
	ID           string    `json:"id"`
	Signature    string    `json:"signature"`        // normalized signature for matching
	Representative ErrorRecord `json:"representative"`   // first/error example
	Occurrences  int       `json:"occurrences"`
	FirstSeen    time.Time `json:"first_seen"`
	LastSeen     time.Time `json:"last_seen"`
	Severity     string    `json:"severity"`
	PatternID    string    `json:"pattern_id,omitempty"`  // matched failure pattern
	RootCause    string    `json:"root_cause,omitempty"`
	FixSuggestion string   `json:"fix_suggestion,omitempty"`
	Resolved     bool      `json:"resolved"`
	Resolution   string    `json:"resolution,omitempty"`
}

// FailurePattern is a known failure pattern with root cause and fix.
type FailurePattern struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	Description    string   `json:"description"`
	SignatureRegex string   `json:"signature_regex"`    // regex to match error signatures
	StackFrameHints []string `json:"stack_frame_hints"`  // function/file patterns to look for
	RootCause      string   `json:"root_cause"`
	FixSuggestion  string   `json:"fix_suggestion"`
	Severity       string   `json:"severity"`
	Tags           []string `json:"tags"`
}

// RootCauseAnalysis is the result of analyzing an error or cluster.
type RootCauseAnalysis struct {
	ClusterID       string    `json:"cluster_id"`
	Signature       string    `json:"signature"`
	PatternMatched  bool      `json:"pattern_matched"`
	PatternID       string    `json:"pattern_id,omitempty"`
	RootCause       string    `json:"root_cause"`
	Confidence      float64   `json:"confidence"`       // 0.0 to 1.0
	FixSuggestion   string    `json:"fix_suggestion"`
	Occurrences     int       `json:"occurrences"`
	FirstSeen       time.Time `json:"first_seen"`
	LastSeen        time.Time `json:"last_seen"`
	RelatedClusters []string  `json:"related_clusters,omitempty"` // cluster IDs with similar patterns
}

// Engine performs autonomous failure analysis.
type Engine struct {
	mu          sync.RWMutex
	errors      []ErrorRecord
	clusters    map[string]*ErrorCluster
	patterns    map[string]*FailurePattern
	analyses    []*RootCauseAnalysis
	dir         string
	maxErrors   int
	nextErrorID int
	nextClusterID int
	nextPatternID int
	nextAnalysisID int
}

// NewEngine creates a new failure analysis engine.
func NewEngine(dir string) *Engine {
	return &Engine{
		errors:      make([]ErrorRecord, 0),
		clusters:    make(map[string]*ErrorCluster),
		patterns:    make(map[string]*FailurePattern),
		analyses:    make([]*RootCauseAnalysis, 0),
		dir:         dir,
		maxErrors:   5000,
	}
}

// Load loads stored failure data from disk.
func (e *Engine) Load() error {
	e.mu.Lock()
	defer e.mu.Unlock()

	patternsPath := filepath.Join(e.dir, "patterns.json")
	clustersPath := filepath.Join(e.dir, "clusters.json")

	if _, err := os.Stat(patternsPath); os.IsNotExist(err) {
		return nil
	}

	data, err := os.ReadFile(patternsPath)
	if err != nil {
		return err
	}
	var patterns []*FailurePattern
	if err := json.Unmarshal(data, &patterns); err != nil {
		return err
	}
	for _, p := range patterns {
		e.patterns[p.ID] = p
		e.nextPatternID++
	}

	if _, err := os.Stat(clustersPath); os.IsNotExist(err) {
		return nil
	}

	data, err = os.ReadFile(clustersPath)
	if err != nil {
		return err
	}
	var clusters []*ErrorCluster
	if err := json.Unmarshal(data, &clusters); err != nil {
		return err
	}
	for _, c := range clusters {
		e.clusters[c.ID] = c
		e.nextClusterID++
	}

	return nil
}

// Save persists failure data to disk.
func (e *Engine) Save() error {
	e.mu.RLock()
	defer e.mu.RUnlock()

	if err := os.MkdirAll(e.dir, 0o755); err != nil {
		return err
	}

	patterns := make([]*FailurePattern, 0, len(e.patterns))
	for _, p := range e.patterns {
		patterns = append(patterns, p)
	}
	data, err := json.MarshalIndent(patterns, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(e.dir, "patterns.json"), data, 0o644); err != nil {
		return err
	}

	clusters := make([]*ErrorCluster, 0, len(e.clusters))
	for _, c := range e.clusters {
		clusters = append(clusters, c)
	}
	data, err = json.MarshalIndent(clusters, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(e.dir, "clusters.json"), data, 0o644)
}

// RecordError records a new error occurrence and performs initial analysis.
func (e *Engine) RecordError(message, errorType, stackTrace string, context map[string]string, severity string) *ErrorRecord {
	e.mu.Lock()
	defer e.mu.Unlock()

	e.nextErrorID++
	record := ErrorRecord{
		ID:         fmt.Sprintf("err-%d", e.nextErrorID),
		Timestamp:  time.Now(),
		Message:    message,
		ErrorType:  errorType,
		StackTrace: stackTrace,
		Context:    context,
		Severity:   severity,
	}

	// Parse stack trace
	record.StackFrames = parseStackTrace(stackTrace)

	// Generate signature and find or create cluster
	signature := generateSignature(record)
	cluster := e.findOrCreateClusterLocked(record, signature)
	record.ClusterID = cluster.ID

	e.errors = append(e.errors, record)

	// Cap errors list
	if len(e.errors) > e.maxErrors {
		e.errors = e.errors[len(e.errors)-e.maxErrors:]
	}

	// Perform root cause analysis
	analysis := e.analyzeClusterLocked(cluster)
	e.analyses = append(e.analyses, analysis)

	return &record
}

// parseStackTrace extracts stack frames from a Go stack trace string.
func parseStackTrace(stackTrace string) []StackFrame {
	var frames []StackFrame
	if stackTrace == "" {
		return frames
	}

	// Match patterns like:
	// /path/to/file.go:42 +0x1a functionName
	// or
	// functionName() at /path/to/file.go:42
	re := regexp.MustCompile(`([\w./_-]+\.go):(\d+)`)
	lines := strings.Split(stackTrace, "\n")
	for _, line := range lines {
		matches := re.FindStringSubmatch(line)
		if len(matches) >= 3 {
			file := matches[1]
			var lineNum int
			fmt.Sscanf(matches[2], "%d", &lineNum)

			// Extract function name if present (format: file:line +0xoffset functionName)
			function := ""
			if fnMatch := regexp.MustCompile(`\+0x[0-9a-f]+\s+([\w./]+)$`).FindStringSubmatch(line); len(fnMatch) >= 2 {
				function = fnMatch[1]
			}

			frames = append(frames, StackFrame{
				Function: function,
				File:     file,
				Line:     lineNum,
			})
		}
	}
	return frames
}

// generateSignature creates a normalized signature for error clustering.
func generateSignature(record ErrorRecord) string {
	// Normalize the error message: remove variable parts (numbers, paths, IDs)
	msg := record.Message
	msg = regexp.MustCompile(`\d+`).ReplaceAllString(msg, "N")        // numbers -> N
	msg = regexp.MustCompile(`/[^\s"]+`).ReplaceAllString(msg, "PATH") // paths -> PATH
	msg = regexp.MustCompile(`[a-f0-9]{8,}`).ReplaceAllString(msg, "HASH") // hashes -> HASH
	msg = strings.TrimSpace(msg)

	// Include top stack frames for context
	var frameSigParts []string
	for i, frame := range record.StackFrames {
		if i >= 3 {
			break
		}
		if frame.Function != "" {
			frameSigParts = append(frameSigParts, frame.Function)
		} else if frame.File != "" {
			frameSigParts = append(frameSigParts, filepath.Base(frame.File))
		}
	}

	signature := msg
	if len(frameSigParts) > 0 {
		signature += " | " + strings.Join(frameSigParts, " > ")
	}

	// Hash the signature for stable ID
	return signature
}

// findOrCreateClusterLocked finds an existing cluster matching the signature or creates a new one.
func (e *Engine) findOrCreateClusterLocked(record ErrorRecord, signature string) *ErrorCluster {
	// Look for existing cluster with same signature
	for _, c := range e.clusters {
		if c.Signature == signature {
			c.Occurrences++
			c.LastSeen = record.Timestamp
			if record.Severity == "critical" || record.Severity == "high" {
				c.Severity = record.Severity
			}
			return c
		}
	}

	// Look for similar cluster (same error type, similar message prefix)
	for _, c := range e.clusters {
		if c.Representative.ErrorType == record.ErrorType && similarMessages(c.Representative.Message, record.Message) {
			c.Occurrences++
			c.LastSeen = record.Timestamp
			return c
		}
	}

	// Create new cluster
	e.nextClusterID++
	cluster := &ErrorCluster{
		ID:           fmt.Sprintf("cl-%d", e.nextClusterID),
		Signature:    signature,
		Representative: record,
		Occurrences:  1,
		FirstSeen:    record.Timestamp,
		LastSeen:     record.Timestamp,
		Severity:     record.Severity,
	}
	e.clusters[cluster.ID] = cluster
	return cluster
}

// similarMessages checks if two error messages are similar (same first 3 words or 70% overlap).
func similarMessages(a, b string) bool {
	aWords := strings.Fields(strings.ToLower(a))
	bWords := strings.Fields(strings.ToLower(b))
	if len(aWords) == 0 || len(bWords) == 0 {
		return false
	}
	minLen := len(aWords)
	if len(bWords) < minLen {
		minLen = len(bWords)
	}
	matches := 0
	for i := 0; i < minLen; i++ {
		if aWords[i] == bWords[i] {
			matches++
		}
	}
	return float64(matches)/float64(minLen) >= 0.7
}

// analyzeClusterLocked performs root cause analysis on a cluster.
func (e *Engine) analyzeClusterLocked(cluster *ErrorCluster) *RootCauseAnalysis {
	e.nextAnalysisID++
	analysis := &RootCauseAnalysis{
		ClusterID:   cluster.ID,
		Signature:   cluster.Signature,
		Occurrences: cluster.Occurrences,
		FirstSeen:   cluster.FirstSeen,
		LastSeen:    cluster.LastSeen,
	}

	// Try to match against known failure patterns
	bestPattern := e.matchPatternLocked(cluster)
	if bestPattern != nil {
		analysis.PatternMatched = true
		analysis.PatternID = bestPattern.ID
		analysis.RootCause = bestPattern.RootCause
		analysis.FixSuggestion = bestPattern.FixSuggestion
		analysis.Confidence = 0.85

		// Update cluster with pattern info
		cluster.PatternID = bestPattern.ID
		cluster.RootCause = bestPattern.RootCause
		cluster.FixSuggestion = bestPattern.FixSuggestion
	} else {
		// Generate heuristic root cause from stack frames
		analysis.RootCause = e.heuristicRootCause(cluster)
		analysis.FixSuggestion = e.heuristicFix(cluster)
		analysis.Confidence = 0.4
	}

	// Find related clusters (same error type, different signature)
	for _, c := range e.clusters {
		if c.ID != cluster.ID && c.Representative.ErrorType == cluster.Representative.ErrorType {
			analysis.RelatedClusters = append(analysis.RelatedClusters, c.ID)
		}
	}

	return analysis
}

// matchPatternLocked finds the best matching failure pattern for a cluster.
func (e *Engine) matchPatternLocked(cluster *ErrorCluster) *FailurePattern {
	var best *FailurePattern
	bestScore := 0.0

	for _, p := range e.patterns {
		score := 0.0

		// Check signature regex
		if p.SignatureRegex != "" {
			matched, _ := regexp.MatchString(p.SignatureRegex, cluster.Signature)
			if matched {
				score += 0.5
			}
		}

		// Check stack frame hints
		for _, hint := range p.StackFrameHints {
			for _, frame := range cluster.Representative.StackFrames {
				if strings.Contains(frame.Function, hint) || strings.Contains(frame.File, hint) {
					score += 0.1
				}
			}
		}

		// Check error type match via tags
		for _, tag := range p.Tags {
			if strings.EqualFold(tag, cluster.Representative.ErrorType) {
				score += 0.3
			}
		}

		if score > bestScore && score >= 0.5 {
			bestScore = score
			best = p
		}
	}

	return best
}

// heuristicRootCause generates a heuristic root cause from stack frames.
func (e *Engine) heuristicRootCause(cluster *ErrorCluster) string {
	if len(cluster.Representative.StackFrames) == 0 {
		return "unknown root cause - no stack trace available"
	}

	topFrame := cluster.Representative.StackFrames[0]
	cause := fmt.Sprintf("error in %s", topFrame.Function)
	if topFrame.File != "" {
		cause += fmt.Sprintf(" at %s:%d", filepath.Base(topFrame.File), topFrame.Line)
	}
	cause += fmt.Sprintf(" - %s", cluster.Signature)
	return cause
}

// heuristicFix generates a heuristic fix suggestion.
func (e *Engine) heuristicFix(cluster *ErrorCluster) string {
	switch cluster.Representative.ErrorType {
	case "timeout":
		return "increase timeout duration or implement retry with backoff"
	case "connection_refused", "connection_reset":
		return "verify service is running and check network connectivity"
	case "permission_denied":
		return "check file/directory permissions and user privileges"
	case "panic":
		return "add nil checks and bounds validation before the panic point"
	case "not_found":
		return "verify resource existence before access or implement graceful handling"
	default:
		return "review error context and stack trace for root cause"
	}
}

// RegisterPattern registers a known failure pattern.
func (e *Engine) RegisterPattern(pattern *FailurePattern) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if pattern.ID == "" {
		e.nextPatternID++
		pattern.ID = fmt.Sprintf("pat-%d", e.nextPatternID)
	}
	e.patterns[pattern.ID] = pattern

	// Re-analyze existing clusters against the new pattern
	for _, c := range e.clusters {
		if c.PatternID == "" {
			matched := e.matchPatternLocked(c)
			if matched != nil {
				c.PatternID = matched.ID
				c.RootCause = matched.RootCause
				c.FixSuggestion = matched.FixSuggestion
			}
		}
	}
}

// GetClusters returns all error clusters.
func (e *Engine) GetClusters() []*ErrorCluster {
	e.mu.RLock()
	defer e.mu.RUnlock()

	clusters := make([]*ErrorCluster, 0, len(e.clusters))
	for _, c := range e.clusters {
		clusters = append(clusters, c)
	}
	sort.Slice(clusters, func(i, j int) bool {
		return clusters[i].Occurrences > clusters[j].Occurrences
	})
	return clusters
}

// GetClustersBySeverity returns clusters filtered by severity.
func (e *Engine) GetClustersBySeverity(severity string) []*ErrorCluster {
	e.mu.RLock()
	defer e.mu.RUnlock()

	var result []*ErrorCluster
	for _, c := range e.clusters {
		if c.Severity == severity {
			result = append(result, c)
		}
	}
	return result
}

// GetAnalyses returns all root cause analyses.
func (e *Engine) GetAnalyses() []*RootCauseAnalysis {
	e.mu.RLock()
	defer e.mu.RUnlock()

	analyses := make([]*RootCauseAnalysis, len(e.analyses))
	copy(analyses, e.analyses)
	return analyses
}

// GetAnalysisForCluster returns the latest analysis for a cluster.
func (e *Engine) GetAnalysisForCluster(clusterID string) *RootCauseAnalysis {
	e.mu.RLock()
	defer e.mu.RUnlock()

	// Find the latest analysis for this cluster
	var latest *RootCauseAnalysis
	for _, a := range e.analyses {
		if a.ClusterID == clusterID {
			latest = a
		}
	}
	return latest
}

// GetPatterns returns all registered failure patterns.
func (e *Engine) GetPatterns() []*FailurePattern {
	e.mu.RLock()
	defer e.mu.RUnlock()

	patterns := make([]*FailurePattern, 0, len(e.patterns))
	for _, p := range e.patterns {
		patterns = append(patterns, p)
	}
	return patterns
}

// ResolveCluster marks a cluster as resolved.
func (e *Engine) ResolveCluster(clusterID, resolution string) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if c, ok := e.clusters[clusterID]; ok {
		c.Resolved = true
		c.Resolution = resolution
	}

	// Mark all errors in this cluster as resolved
	for i := range e.errors {
		if e.errors[i].ClusterID == clusterID {
			e.errors[i].Resolved = true
			e.errors[i].Resolution = resolution
		}
	}
}

// Stats returns engine statistics.
type Stats struct {
	ErrorCount     int `json:"error_count"`
	ClusterCount   int `json:"cluster_count"`
	PatternCount   int `json:"pattern_count"`
	AnalysisCount  int `json:"analysis_count"`
	ResolvedCount  int `json:"resolved_count"`
	UnresolvedCount int `json:"unresolved_count"`
}

// Stats returns engine statistics.
func (e *Engine) Stats() Stats {
	e.mu.RLock()
	defer e.mu.RUnlock()

	resolved := 0
	unresolved := 0
	for _, c := range e.clusters {
		if c.Resolved {
			resolved++
		} else {
			unresolved++
		}
	}

	return Stats{
		ErrorCount:     len(e.errors),
		ClusterCount:   len(e.clusters),
		PatternCount:   len(e.patterns),
		AnalysisCount:  len(e.analyses),
		ResolvedCount:  resolved,
		UnresolvedCount: unresolved,
	}
}

// DefaultPatterns returns a set of common failure patterns.
func DefaultPatterns() []*FailurePattern {
	return []*FailurePattern{
		{
			ID:             "pat-timeout",
			Name:           "Operation Timeout",
			Description:    "An operation exceeded its timeout threshold",
			SignatureRegex: `(?i)(timeout|deadline exceeded|context deadline)`,
			StackFrameHints: []string{"http", "client", "Get", "Post", "Do"},
			RootCause:      "Target service or operation took too long to respond",
			FixSuggestion:  "Increase timeout duration, implement retry with exponential backoff, or optimize the slow operation",
			Severity:       "high",
			Tags:           []string{"timeout"},
		},
		{
			ID:             "pat-connection-refused",
			Name:           "Connection Refused",
			Description:    "A network connection was refused by the target",
			SignatureRegex: `(?i)(connection refused|connect: connection refused|dial tcp)`,
			StackFrameHints: []string{"net", "Dial", "http", "client"},
			RootCause:      "Target service is not running or not listening on the expected port",
			FixSuggestion:  "Verify the target service is running, check firewall rules, and confirm the correct host:port",
			Severity:       "critical",
			Tags:           []string{"connection_refused"},
		},
		{
			ID:             "pat-permission-denied",
			Name:           "Permission Denied",
			Description:    "File or resource access was denied",
			SignatureRegex: `(?i)(permission denied|access denied|forbidden)`,
			StackFrameHints: []string{"os", "Open", "Create", "Chmod"},
			RootCause:      "Insufficient file system permissions for the operation",
			FixSuggestion:  "Check file/directory permissions, verify user privileges, or adjust the permission policy",
			Severity:       "medium",
			Tags:           []string{"permission_denied"},
		},
		{
			ID:             "pat-nil-pointer",
			Name:           "Nil Pointer Dereference",
			Description:    "A nil pointer was dereferenced causing a panic",
			SignatureRegex: `(?i)(nil pointer|invalid memory address|nil dereference)`,
			StackFrameHints: []string{},
			RootCause:      "A variable was nil when it was expected to have a value",
			FixSuggestion:  "Add nil checks before dereferencing pointers, or initialize variables properly",
			Severity:       "high",
			Tags:           []string{"panic"},
		},
		{
			ID:             "pat-not-found",
			Name:           "Resource Not Found",
			Description:    "A requested resource could not be found",
			SignatureRegex: `(?i)(not found|no such file|does not exist|404)`,
			StackFrameHints: []string{"os", "Open", "Stat", "Get"},
			RootCause:      "The referenced file, directory, or resource does not exist",
			FixSuggestion:  "Verify the resource path exists before accessing, or implement graceful handling for missing resources",
			Severity:       "low",
			Tags:           []string{"not_found"},
		},
	}
}

// RegisterDefaultPatterns registers the default failure patterns.
func (e *Engine) RegisterDefaultPatterns() {
	for _, p := range DefaultPatterns() {
		e.RegisterPattern(p)
	}
}
