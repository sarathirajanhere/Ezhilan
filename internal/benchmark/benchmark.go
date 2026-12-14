package benchmark

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// BenchmarkResult represents the result of running a benchmark task.
type BenchmarkResult struct {
	ID           string    `json:"id"`
	BenchmarkID  string    `json:"benchmark_id"`
	Model        string    `json:"model"`
	Status       string    `json:"status"`       // passed, failed, error
	StartTime    time.Time `json:"start_time"`
	EndTime      time.Time `json:"end_time"`
	Duration     float64   `json:"duration_seconds"`
	InputTokens  int       `json:"input_tokens"`
	OutputTokens int       `json:"output_tokens"`
	CostUSD      float64   `json:"cost_usd"`
	Error        string    `json:"error,omitempty"`
	Notes        string    `json:"notes,omitempty"`
}

// Benchmark defines a standard coding task with known-good evaluation.
type Benchmark struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Task        string   `json:"task"`         // natural language task description
	TestCommand string   `json:"test_command"` // command to verify success
	Expected    string   `json:"expected"`     // expected output pattern
	Category    string   `json:"category"`     // e.g., "file_manipulation", "api_integration", "algorithm"
	Difficulty  string   `json:"difficulty"`   // easy, medium, hard
	TimeLimit   int      `json:"time_limit"`   // seconds
}

// BenchmarkSuite is a collection of benchmarks.
type BenchmarkSuite struct {
	ID        string       `json:"id"`
	Name      string       `json:"name"`
	Benchmarks []*Benchmark `json:"benchmarks"`
}

// BenchmarkLab runs and tracks benchmarks.
type BenchmarkLab struct {
	benchmarks map[string]*Benchmark
	suites     map[string]*BenchmarkSuite
	results    []*BenchmarkResult
	mu         sync.RWMutex
	dir        string
}

// NewBenchmarkLab creates a new benchmark laboratory.
func NewBenchmarkLab(dir string) *BenchmarkLab {
	return &BenchmarkLab{
		benchmarks: make(map[string]*Benchmark),
		suites:     make(map[string]*BenchmarkSuite),
		results:    []*BenchmarkResult{},
		dir:        dir,
	}
}

// Load loads benchmarks and suites from disk.
func (bl *BenchmarkLab) Load() error {
	bl.mu.Lock()
	defer bl.mu.Unlock()

	benchDir := filepath.Join(bl.dir, "benchmarks")
	if _, err := os.Stat(benchDir); os.IsNotExist(err) {
		return nil // no benchmarks yet
	}

	entries, err := os.ReadDir(benchDir)
	if err != nil {
		return err
	}

	for _, entry := range entries {
		if !entry.IsDir() && filepath.Ext(entry.Name()) == ".json" {
			data, err := os.ReadFile(filepath.Join(benchDir, entry.Name()))
			if err != nil {
				continue
			}
			// Try benchmark first
			var bench Benchmark
			if err := json.Unmarshal(data, &bench); err == nil && bench.ID != "" {
				bl.benchmarks[bench.ID] = &bench
				continue
			}
			// Try suite
			var suite BenchmarkSuite
			if err := json.Unmarshal(data, &suite); err == nil && suite.ID != "" {
				bl.suites[suite.ID] = &suite
			}
		}
	}
	return nil
}

// Save persists benchmarks and suites to disk.
func (bl *BenchmarkLab) Save() error {
	bl.mu.RLock()
	defer bl.mu.RUnlock()

	benchDir := filepath.Join(bl.dir, "benchmarks")
	if err := os.MkdirAll(benchDir, 0o755); err != nil {
		return err
	}

	for _, bench := range bl.benchmarks {
		data, err := json.MarshalIndent(bench, "", "  ")
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(benchDir, bench.ID+".json"), data, 0o644); err != nil {
			return err
		}
	}

	for _, suite := range bl.suites {
		data, err := json.MarshalIndent(suite, "", "  ")
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(benchDir, suite.ID+".json"), data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// RegisterBenchmark adds a benchmark to the lab.
func (bl *BenchmarkLab) RegisterBenchmark(b *Benchmark) {
	bl.mu.Lock()
	defer bl.mu.Unlock()
	bl.benchmarks[b.ID] = b
}

// RegisterSuite adds a benchmark suite.
func (bl *BenchmarkLab) RegisterSuite(s *BenchmarkSuite) {
	bl.mu.Lock()
	defer bl.mu.Unlock()
	bl.suites[s.ID] = s
}

// GetBenchmark returns a benchmark by ID.
func (bl *BenchmarkLab) GetBenchmark(id string) (*Benchmark, error) {
	bl.mu.RLock()
	defer bl.mu.RUnlock()

	b, exists := bl.benchmarks[id]
	if !exists {
		return nil, fmt.Errorf("benchmark %s not found", id)
	}
	return b, nil
}

// GetAllBenchmarks returns all benchmarks.
func (bl *BenchmarkLab) GetAllBenchmarks() []*Benchmark {
	bl.mu.RLock()
	defer bl.mu.RUnlock()

	benchmarks := make([]*Benchmark, 0, len(bl.benchmarks))
	for _, b := range bl.benchmarks {
		benchmarks = append(benchmarks, b)
	}
	return benchmarks
}

// RunBenchmark runs a single benchmark against a model via an executor function.
// The executor function takes a task string and returns (output, tokens, cost, error).
type BenchmarkExecutor func(task string) (output string, inputTokens int, outputTokens int, costUSD float64, err error)

func (bl *BenchmarkLab) RunBenchmark(benchmarkID, model string, executor BenchmarkExecutor) (*BenchmarkResult, error) {
	bl.mu.Lock()
	defer bl.mu.Unlock()

	b, exists := bl.benchmarks[benchmarkID]
	if !exists {
		return nil, fmt.Errorf("benchmark %s not found", benchmarkID)
	}

	start := time.Now()
	output, inputTokens, outputTokens, costUSD, err := executor(b.Task)
	end := time.Now()

	result := &BenchmarkResult{
		ID:           fmt.Sprintf("bench-result-%d", time.Now().UnixNano()),
		BenchmarkID:  benchmarkID,
		Model:        model,
		StartTime:    start,
		EndTime:      end,
		Duration:     end.Sub(start).Seconds(),
		InputTokens:  inputTokens,
		OutputTokens: outputTokens,
		CostUSD:      costUSD,
	}

	if err != nil {
		result.Status = "error"
		result.Error = err.Error()
	} else {
		// Check if output matches expected
		if b.Expected != "" && !strings.Contains(output, b.Expected) {
			result.Status = "failed"
			result.Error = fmt.Sprintf("expected output to contain: %s, got: %s", b.Expected, output)
		} else {
			result.Status = "passed"
		}
	}

	bl.results = append(bl.results, result)
	return result, nil
}

// RunSuite runs all benchmarks in a suite against a model.
func (bl *BenchmarkLab) RunSuite(suiteID, model string, executor BenchmarkExecutor) ([]*BenchmarkResult, error) {
	bl.mu.Lock()
	defer bl.mu.Unlock()

	s, exists := bl.suites[suiteID]
	if !exists {
		return nil, fmt.Errorf("suite %s not found", suiteID)
	}

	var results []*BenchmarkResult
	for _, bench := range s.Benchmarks {
		result, err := bl.RunBenchmark(bench.ID, model, executor)
		if err != nil {
			return nil, err
		}
		results = append(results, result)
	}
	return results, nil
}

// GetResults returns all benchmark results.
func (bl *BenchmarkLab) GetResults() []*BenchmarkResult {
	bl.mu.RLock()
	defer bl.mu.RUnlock()

	result := make([]*BenchmarkResult, len(bl.results))
	copy(result, bl.results)
	return result
}

// GetResultsForModel returns results for a specific model.
func (bl *BenchmarkLab) GetResultsForModel(model string) []*BenchmarkResult {
	bl.mu.RLock()
	defer bl.mu.RUnlock()

	var results []*BenchmarkResult
	for _, r := range bl.results {
		if r.Model == model {
			results = append(results, r)
		}
	}
	return results
}

// CompareModels compares two models across all benchmarks.
func (bl *BenchmarkLab) CompareModels(modelA, modelB string) *ComparisonResult {
	bl.mu.RLock()
	defer bl.mu.RUnlock()

	resultsA := bl.GetResultsForModel(modelA)
	resultsB := bl.GetResultsForModel(modelB)

	comp := &ComparisonResult{
		ModelA: modelA,
		ModelB: modelB,
	}

	passedA, failedA := 0, 0
	passedB, failedB := 0, 0
	costA, costB := 0.0, 0.0
	durA, durB := 0.0, 0.0
	tokA, tokB := 0, 0

	for _, r := range resultsA {
		if r.Status == "passed" {
			passedA++
		} else {
			failedA++
		}
		costA += r.CostUSD
		durA += r.Duration
		tokA += r.InputTokens + r.OutputTokens
	}

	for _, r := range resultsB {
		if r.Status == "passed" {
			passedB++
		} else {
			failedB++
		}
		costB += r.CostUSD
		durB += r.Duration
		tokB += r.InputTokens + r.OutputTokens
	}

	comp.PassedA = passedA
	comp.FailedA = failedA
	comp.PassedB = passedB
	comp.FailedB = failedB
	comp.CostA = costA
	comp.CostB = costB
	comp.DurationA = durA
	comp.DurationB = durB
	comp.TokensA = tokA
	comp.TokensB = tokB

	if len(resultsA) > 0 {
		comp.PassRateA = float64(passedA) / float64(len(resultsA)) * 100
	}
	if len(resultsB) > 0 {
		comp.PassRateB = float64(passedB) / float64(len(resultsB)) * 100
	}

	return comp
}

// ComparisonResult compares two models.
type ComparisonResult struct {
	ModelA    string  `json:"model_a"`
	ModelB    string  `json:"model_b"`
	PassedA   int     `json:"passed_a"`
	FailedA   int     `json:"failed_a"`
	PassedB   int     `json:"passed_b"`
	FailedB   int     `json:"failed_b"`
	PassRateA float64 `json:"pass_rate_a"`
	PassRateB float64 `json:"pass_rate_b"`
	CostA     float64 `json:"cost_a"`
	CostB     float64 `json:"cost_b"`
	DurationA float64 `json:"duration_a"`
	DurationB float64 `json:"duration_b"`
	TokensA   int     `json:"tokens_a"`
	TokensB   int     `json:"tokens_b"`
}

// DefaultBenchmarks returns a set of default coding benchmarks.
func DefaultBenchmarks() []*Benchmark {
	return []*Benchmark{
		{
			ID:          "bench-read-file",
			Name:        "Read and parse a file",
			Description: "Read a file and extract specific information",
			Task:        "Read the file /tmp/test_read_file.txt and extract the first line. Output only the first line.",
			TestCommand: "",
			Expected:    "",
			Category:    "file_manipulation",
			Difficulty:  "easy",
			TimeLimit:   30,
		},
		{
			ID:          "bench-write-file",
			Name:        "Write a file with specific content",
			Description: "Write a file with given content and verify it was written correctly",
			Task:        "Create a file at /tmp/test_write_file.txt with the content 'Hello from Ezhilan benchmark'. Then read it back and confirm the content matches.",
			TestCommand: "",
			Expected:    "Hello from Ezhilan benchmark",
			Category:    "file_manipulation",
			Difficulty:  "easy",
			TimeLimit:   30,
		},
		{
			ID:          "bench-list-directory",
			Name:        "List directory contents",
			Description: "List the contents of a directory",
			Task:        "List the files in /tmp directory. Output the filenames, one per line.",
			TestCommand: "",
			Expected:    "",
			Category:    "file_manipulation",
			Difficulty:  "easy",
			TimeLimit:   30,
		},
		{
			ID:          "bench-multi-edit",
			Name:        "Multi-edit a file",
			Description: "Apply multiple find/replace edits to a file atomically",
			Task:        "Create a file at /tmp/test_multi_edit.txt with content 'line1\nline2\nline3\n'. Then apply edits: replace 'line1' with 'FIRST', replace 'line3' with 'THIRD'. Output the final file content.",
			TestCommand: "",
			Expected:    "FIRST",
			Category:    "file_manipulation",
			Difficulty:  "medium",
			TimeLimit:   30,
		},
	}
}

// RegisterDefaultBenchmarks registers the default benchmarks.
func (bl *BenchmarkLab) RegisterDefaultBenchmarks() {
	for _, b := range DefaultBenchmarks() {
		bl.RegisterBenchmark(b)
	}
}
