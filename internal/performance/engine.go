package performance

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// MetricType categorizes a performance measurement.
type MetricType string

const (
	MetricExecutionTime MetricType = "execution_time"
	MetricMemoryUsage   MetricType = "memory_usage"
	MetricTokenUsage    MetricType = "token_usage"
	MetricCost          MetricType = "cost"
	MetricToolCallTime  MetricType = "tool_call_time"
	MetricProviderLatency MetricType = "provider_latency"
)

// MetricPoint is a single performance measurement.
type MetricPoint struct {
	Timestamp time.Time            `json:"timestamp"`
	Type      MetricType           `json:"type"`
	Operation string               `json:"operation"`   // e.g., "read_file", "llm_chat", "shell_exec"
	Value     float64              `json:"value"`       // measured value (ms, MB, tokens, USD)
	Unit      string               `json:"unit"`        // ms, MB, tokens, USD
	Metadata  map[string]string    `json:"metadata"`    // extra context (model, file_size, etc.)
}

// Profile aggregates metrics for an operation type.
type Profile struct {
	Operation    string     `json:"operation"`
	MetricType   MetricType `json:"metric_type"`
	Count        int        `json:"count"`
	Min          float64    `json:"min"`
	Max          float64    `json:"max"`
	Avg          float64    `json:"avg"`
	P50          float64    `json:"p50"`
	P95          float64    `json:"p95"`
	P99          float64    `json:"p99"`
	Total        float64    `json:"total"`
	Unit         string     `json:"unit"`
	LastUpdated  time.Time  `json:"last_updated"`
}

// Bottleneck represents a performance bottleneck.
type Bottleneck struct {
	ID          string    `json:"id"`
	Operation   string    `json:"operation"`
	MetricType  MetricType `json:"metric_type"`
	Severity    string    `json:"severity"`    // low, medium, high, critical
	Description string    `json:"description"`
	AvgValue    float64   `json:"avg_value"`
	Baseline    float64   `json:"baseline"`
	Ratio       float64   `json:"ratio"`       // avg / baseline
	Count       int       `json:"count"`
	FirstSeen   time.Time `json:"first_seen"`
	LastSeen    time.Time `json:"last_seen"`
	Suggestions []string  `json:"suggestions"`
}

// OptimizationSuggestion is a recommended optimization.
type OptimizationSuggestion struct {
	ID          string   `json:"id"`
	Operation   string   `json:"operation"`
	Type        string   `json:"type"`        // caching, parallelization, batching, etc.
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Impact      string   `json:"impact"`      // low, medium, high
	Effort      string   `json:"effort"`      // low, medium, high
	EstimatedSavings float64 `json:"estimated_savings"` // percent
	Evidence    []string `json:"evidence"`    // metric IDs supporting this
}

// Baseline is a stored performance baseline for comparison.
type Baseline struct {
	Operation   string     `json:"operation"`
	MetricType  MetricType `json:"metric_type"`
	AvgValue    float64    `json:"avg_value"`
	P95Value    float64    `json:"p95_value"`
	SampleSize  int        `json:"sample_size"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

// Engine tracks performance metrics and detects bottlenecks.
type Engine struct {
	mu        sync.RWMutex
	metrics   []MetricPoint
	profiles  map[string]*Profile   // key: operation+metric_type
	bottlenecks map[string]*Bottleneck
	suggestions []*OptimizationSuggestion
	baselines  map[string]*Baseline   // key: operation+metric_type
	dir        string
	maxMetrics int                   // cap on stored metrics
}

// NewEngine creates a new performance optimization engine.
func NewEngine(dir string) *Engine {
	return &Engine{
		metrics:      make([]MetricPoint, 0),
		profiles:     make(map[string]*Profile),
		bottlenecks:  make(map[string]*Bottleneck),
		suggestions:  make([]*OptimizationSuggestion, 0),
		baselines:    make(map[string]*Baseline),
		dir:          dir,
		maxMetrics:   10000,
	}
}

// Load loads stored performance data from disk.
func (e *Engine) Load() error {
	e.mu.Lock()
	defer e.mu.Unlock()

	profilesPath := filepath.Join(e.dir, "profiles.json")
	baselinesPath := filepath.Join(e.dir, "baselines.json")
	bottlenecksPath := filepath.Join(e.dir, "bottlenecks.json")

	if _, err := os.Stat(profilesPath); os.IsNotExist(err) {
		return nil
	}

	data, err := os.ReadFile(profilesPath)
	if err != nil {
		return err
	}
	var profiles []*Profile
	if err := json.Unmarshal(data, &profiles); err != nil {
		return err
	}
	for _, p := range profiles {
		key := profileKey(p.Operation, p.MetricType)
		e.profiles[key] = p
	}

	if _, err := os.Stat(baselinesPath); os.IsNotExist(err) {
		return nil
	}

	data, err = os.ReadFile(baselinesPath)
	if err != nil {
		return err
	}
	var baselines []*Baseline
	if err := json.Unmarshal(data, &baselines); err != nil {
		return err
	}
	for _, b := range baselines {
		key := profileKey(b.Operation, b.MetricType)
		e.baselines[key] = b
	}

	if _, err := os.Stat(bottlenecksPath); os.IsNotExist(err) {
		return nil
	}

	data, err = os.ReadFile(bottlenecksPath)
	if err != nil {
		return err
	}
	var bottlenecks []*Bottleneck
	if err := json.Unmarshal(data, &bottlenecks); err != nil {
		return err
	}
	for _, b := range bottlenecks {
		e.bottlenecks[b.ID] = b
	}

	return nil
}

// Save persists performance data to disk.
func (e *Engine) Save() error {
	e.mu.RLock()
	defer e.mu.RUnlock()

	if err := os.MkdirAll(e.dir, 0o755); err != nil {
		return err
	}

	profiles := make([]*Profile, 0, len(e.profiles))
	for _, p := range e.profiles {
		profiles = append(profiles, p)
	}
	data, err := json.MarshalIndent(profiles, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(e.dir, "profiles.json"), data, 0o644); err != nil {
		return err
	}

	baselines := make([]*Baseline, 0, len(e.baselines))
	for _, b := range e.baselines {
		baselines = append(baselines, b)
	}
	data, err = json.MarshalIndent(baselines, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(e.dir, "baselines.json"), data, 0o644); err != nil {
		return err
	}

	bottlenecks := make([]*Bottleneck, 0, len(e.bottlenecks))
	for _, b := range e.bottlenecks {
		bottlenecks = append(bottlenecks, b)
	}
	data, err = json.MarshalIndent(bottlenecks, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(e.dir, "bottlenecks.json"), data, 0o644)
}

// Record records a performance metric point.
func (e *Engine) Record(metricType MetricType, operation string, value float64, unit string, metadata map[string]string) {
	e.mu.Lock()
	defer e.mu.Unlock()

	point := MetricPoint{
		Timestamp: time.Now(),
		Type:      metricType,
		Operation: operation,
		Value:     value,
		Unit:      unit,
		Metadata:  metadata,
	}
	e.metrics = append(e.metrics, point)

	// Cap metrics list
	if len(e.metrics) > e.maxMetrics {
		e.metrics = e.metrics[len(e.metrics)-e.maxMetrics:]
	}

	// Update profile
	key := profileKey(operation, metricType)
	profile, exists := e.profiles[key]
	if !exists {
		profile = &Profile{
			Operation:   operation,
			MetricType:  metricType,
			Unit:        unit,
			LastUpdated: time.Now(),
		}
		e.profiles[key] = profile
	}
	profile.Count++
	profile.Total += value
	profile.Avg = profile.Total / float64(profile.Count)
	if profile.Count == 1 || value < profile.Min {
		profile.Min = value
	}
	if profile.Count == 1 || value > profile.Max {
		profile.Max = value
	}
	profile.LastUpdated = time.Now()

	// Recompute percentiles
	e.computePercentiles(profile)

	// Check for bottlenecks
	e.checkBottleneckLocked(operation, metricType, profile)
}

// computePercentiles calculates p50, p95, p99 from recent metrics for this operation+type.
func (e *Engine) computePercentiles(profile *Profile) {
	var values []float64
	for _, m := range e.metrics {
		if m.Operation == profile.Operation && m.Type == profile.MetricType {
			values = append(values, m.Value)
		}
	}
	if len(values) == 0 {
		return
	}
	sort.Float64s(values)
	n := len(values)
	profile.P50 = percentile(values, 0.50, n)
	profile.P95 = percentile(values, 0.95, n)
	profile.P99 = percentile(values, 0.99, n)
}

func percentile(sorted []float64, p float64, n int) float64 {
	idx := p * float64(n-1)
	lower := int(idx)
	upper := lower + 1
	if upper >= n {
		return sorted[n-1]
	}
	frac := idx - float64(lower)
	return sorted[lower]*(1-frac) + sorted[upper]*frac
}

// profileKey returns the map key for an operation+metric type.
func profileKey(operation string, metricType MetricType) string {
	return string(metricType) + ":" + operation
}

// checkBottleneckLocked compares a profile against its baseline and flags bottlenecks.
func (e *Engine) checkBottleneckLocked(operation string, metricType MetricType, profile *Profile) {
	key := profileKey(operation, metricType)
	baseline, hasBaseline := e.baselines[key]
	if !hasBaseline {
		return
	}

	ratio := profile.Avg / baseline.AvgValue
	if ratio < 1.5 {
		return // not a bottleneck yet
	}

	var severity string
	switch {
	case ratio >= 5.0:
		severity = "critical"
	case ratio >= 3.0:
		severity = "high"
	case ratio >= 2.0:
		severity = "medium"
	default:
		severity = "low"
	}

	bottleneckID := "bn-" + key
	existing, exists := e.bottlenecks[bottleneckID]
	if !exists {
		existing = &Bottleneck{
			ID:          bottleneckID,
			Operation:   operation,
			MetricType:  metricType,
			Severity:    severity,
			Description: fmt.Sprintf("%s %s is %.1fx slower than baseline", operation, metricType, ratio),
			AvgValue:    profile.Avg,
			Baseline:    baseline.AvgValue,
			Ratio:       ratio,
			Count:       1,
			FirstSeen:   time.Now(),
			LastSeen:    time.Now(),
			Suggestions: e.generateSuggestionsLocked(operation, metricType, ratio),
		}
		e.bottlenecks[bottleneckID] = existing
	} else {
		existing.Severity = severity
		existing.AvgValue = profile.Avg
		existing.Ratio = ratio
		existing.Count++
		existing.LastSeen = time.Now()
		existing.Description = fmt.Sprintf("%s %s is %.1fx slower than baseline", operation, metricType, ratio)
		existing.Suggestions = e.generateSuggestionsLocked(operation, metricType, ratio)
	}
}

// generateSuggestionsLocked creates optimization suggestions based on the bottleneck.
func (e *Engine) generateSuggestionsLocked(operation string, metricType MetricType, ratio float64) []string {
	var suggestions []string

	switch metricType {
	case MetricExecutionTime:
		if ratio >= 3.0 {
			suggestions = append(suggestions, "Consider caching results for "+operation)
			suggestions = append(suggestions, "Evaluate parallelizing "+operation+" execution")
			suggestions = append(suggestions, "Profile "+operation+" for algorithmic inefficiencies")
		} else {
			suggestions = append(suggestions, "Monitor "+operation+" execution time trend")
		}
	case MetricTokenUsage:
		if ratio >= 3.0 {
			suggestions = append(suggestions, "Implement context compression for "+operation)
			suggestions = append(suggestions, "Use smaller model for "+operation+" if quality permits")
			suggestions = append(suggestions, "Cache LLM responses for repeated "+operation+" calls")
		}
	case MetricCost:
		if ratio >= 3.0 {
			suggestions = append(suggestions, "Route "+operation+" to a cheaper model provider")
			suggestions = append(suggestions, "Implement request batching for "+operation)
		}
	case MetricMemoryUsage:
		if ratio >= 3.0 {
			suggestions = append(suggestions, "Stream large files instead of loading fully in "+operation)
			suggestions = append(suggestions, "Implement object pooling for "+operation+" allocations")
		}
	}

	if len(suggestions) == 0 {
		suggestions = append(suggestions, "Review "+operation+" implementation for optimization opportunities")
	}
	return suggestions
}

// SetBaseline establishes a performance baseline for comparison.
func (e *Engine) SetBaseline(operation string, metricType MetricType, avgValue, p95Value float64, sampleSize int) {
	e.mu.Lock()
	defer e.mu.Unlock()

	key := profileKey(operation, metricType)
	now := time.Now()
	existing, hasExisting := e.baselines[key]
	if hasExisting {
		existing.AvgValue = (existing.AvgValue*float64(existing.SampleSize) + avgValue*float64(sampleSize)) / float64(existing.SampleSize+sampleSize)
		existing.P95Value = (existing.P95Value*float64(existing.SampleSize) + p95Value*float64(sampleSize)) / float64(existing.SampleSize+sampleSize)
		existing.SampleSize += sampleSize
		existing.UpdatedAt = now
	} else {
		e.baselines[key] = &Baseline{
			Operation:   operation,
			MetricType:  metricType,
			AvgValue:    avgValue,
			P95Value:    p95Value,
			SampleSize:  sampleSize,
			CreatedAt:   now,
			UpdatedAt:   now,
		}
	}
}

// GetProfiles returns all performance profiles.
func (e *Engine) GetProfiles() []*Profile {
	e.mu.RLock()
	defer e.mu.RUnlock()

	profiles := make([]*Profile, 0, len(e.profiles))
	for _, p := range e.profiles {
		profiles = append(profiles, p)
	}
	sort.Slice(profiles, func(i, j int) bool {
		return profiles[i].Avg > profiles[j].Avg
	})
	return profiles
}

// GetBottlenecks returns all detected bottlenecks.
func (e *Engine) GetBottlenecks() []*Bottleneck {
	e.mu.RLock()
	defer e.mu.RUnlock()

	bottlenecks := make([]*Bottleneck, 0, len(e.bottlenecks))
	for _, b := range e.bottlenecks {
		bottlenecks = append(bottlenecks, b)
	}
	sort.Slice(bottlenecks, func(i, j int) bool {
		sevOrder := map[string]int{"critical": 0, "high": 1, "medium": 2, "low": 3}
		oi, oiOk := sevOrder[bottlenecks[i].Severity]
		oj, ojOk := sevOrder[bottlenecks[j].Severity]
		if !oiOk || !ojOk {
			return bottlenecks[i].Ratio > bottlenecks[j].Ratio
		}
		if oi != oj {
			return oi < oj
		}
		return bottlenecks[i].Ratio > bottlenecks[j].Ratio
	})
	return bottlenecks
}

// GetSuggestions returns all optimization suggestions.
func (e *Engine) GetSuggestions() []*OptimizationSuggestion {
	e.mu.RLock()
	defer e.mu.RUnlock()

	suggestions := make([]*OptimizationSuggestion, 0, len(e.suggestions))
	suggestions = append(suggestions, e.suggestions...)
	return suggestions
}

// GenerateSuggestions creates optimization suggestions from current bottlenecks.
func (e *Engine) GenerateSuggestions() []*OptimizationSuggestion {
	e.mu.Lock()
	defer e.mu.Unlock()

	var suggestions []*OptimizationSuggestion
	for _, b := range e.bottlenecks {
		for i, desc := range b.Suggestions {
			s := &OptimizationSuggestion{
				ID:          fmt.Sprintf("opt-%s-%d", b.ID, i),
				Operation:   b.Operation,
				Type:        "performance",
				Title:       "Optimize " + b.Operation,
				Description: desc,
				Impact:      b.Severity,
				Effort:      "medium",
				EstimatedSavings: (b.Ratio - 1.0) / b.Ratio * 100,
				Evidence:    []string{b.ID},
			}
			suggestions = append(suggestions, s)
		}
	}

	// Deduplicate by title
	seen := make(map[string]bool)
	var unique []*OptimizationSuggestion
	for _, s := range suggestions {
		if !seen[s.Title] {
			seen[s.Title] = true
			unique = append(unique, s)
		}
	}
	e.suggestions = unique
	return unique
}

// Stats returns engine statistics.
type Stats struct {
	MetricCount     int `json:"metric_count"`
	ProfileCount    int `json:"profile_count"`
	BottleneckCount int `json:"bottleneck_count"`
	SuggestionCount int `json:"suggestion_count"`
	BaselineCount   int `json:"baseline_count"`
}

// Stats returns engine statistics.
func (e *Engine) Stats() Stats {
	e.mu.RLock()
	defer e.mu.RUnlock()
	return Stats{
		MetricCount:     len(e.metrics),
		ProfileCount:    len(e.profiles),
		BottleneckCount: len(e.bottlenecks),
		SuggestionCount: len(e.suggestions),
		BaselineCount:   len(e.baselines),
	}
}
